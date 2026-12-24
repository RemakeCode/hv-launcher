package system

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"hv-launcher/internal/linuwux/proton"
	"hv-launcher/internal/model"
)

type Inspector struct {
	Reader            Reader
	Runner            CommandRunner
	Paths             Paths
	VerificationStore model.ModuleVerificationStore
	Logger            *slog.Logger
	Runtime           RuntimeInspector
}

type RuntimeInspector interface {
	Inspect(mode model.LaunchMode) model.RuntimeStatus
}

func NewInspector(userHome string) *Inspector {
	return &Inspector{Reader: OSReader{}, Runner: ExecRunner{}, Paths: DefaultPaths(userHome), Logger: slog.Default()}
}

func (i *Inspector) CompatibilityPath() (model.CompatibilityPath, error) {
	_, _, path, _, err := i.compatibility()
	return path, err
}

func (i *Inspector) Status(ctx context.Context, controllerState string) (model.SystemStatus, error) {
	cpu, kernel, path, flags, err := i.compatibility()
	if err != nil {
		return model.SystemStatus{}, err
	}

	modules, moduleErr := i.moduleStatus(ctx, kernel.Release, controllerState)
	if moduleErr != nil {
		return model.SystemStatus{}, moduleErr
	}

	proton := i.protonStatus()

	linuwuxRuntime := i.runtimeStatus(model.ModeLinUwUxRuntime)
	artituxRuntime := i.runtimeStatus(model.ModeArtituxRuntime)

	status := deriveStatusWithRuntimes(cpu, kernel, path, modules, proton, linuwuxRuntime, artituxRuntime, flags)

	return status, nil
}

func (i *Inspector) runtimeStatus(mode model.LaunchMode) model.RuntimeStatus {
	if i.Runtime == nil {
		return model.RuntimeStatus{State: model.RuntimeStateAbsent}
	}

	status := i.Runtime.Inspect(mode)
	if status.State == "" {
		return model.RuntimeStatus{State: model.RuntimeStateAbsent}
	}

	return status
}

func (i *Inspector) ResolveMode(mode model.LaunchMode) (model.LaunchMode, string, error) {
	switch mode {
	case model.ModeProton:
		if !i.protonStatus().Found {
			return "", "", errors.New("LinUwUx Proton is not currently available")
		}
		return mode, "", nil
	case model.ModeLinUwUxRuntime, model.ModeArtituxRuntime:
		status := i.runtimeStatus(mode)
		if status.State == model.RuntimeStateAvailable {
			return mode, status.Path, nil
		}

		if mode == model.ModeLinUwUxRuntime {
			return "", "", errors.New("LinUwUx runtime is not currently available")
		}

		return "", "", errors.New("Artitux runtime is not currently available")
	default:
		return "", "", errors.New("mode must be proton, linuwux-runtime, or artitux-runtime")
	}
}

func (i *Inspector) compatibility() (model.CPUStatus, model.KernelStatus, model.CompatibilityPath, map[string]bool, error) {
	cpuData, err := i.Reader.ReadFile(i.Paths.CPUInfo)
	if err != nil {
		return model.CPUStatus{}, model.KernelStatus{}, model.CompatibilityPathNone, nil, fmt.Errorf("read CPU information: %w", err)
	}

	kernelData, err := i.Reader.ReadFile(i.Paths.KernelRelease)
	if err != nil {
		return model.CPUStatus{}, model.KernelStatus{}, model.CompatibilityPathNone, nil, fmt.Errorf("read kernel release: %w", err)
	}

	dmi := strings.Join([]string{
		readOptional(i.Reader, i.Paths.DMIProduct),
		readOptional(i.Reader, i.Paths.DMIBoard),
		readOptional(i.Reader, i.Paths.DMIVendor),
	}, " ")

	cpu, flags, err := classifyCPU(string(cpuData), dmi)
	if err != nil {
		return model.CPUStatus{}, model.KernelStatus{}, model.CompatibilityPathNone, nil, err
	}

	kernel, err := classifyKernel(strings.TrimSpace(string(kernelData)))
	if err != nil {
		return model.CPUStatus{}, model.KernelStatus{}, model.CompatibilityPathNone, nil, err
	}

	return cpu, kernel, selectPath(cpu, kernel), flags, nil
}

func classifyCPU(cpuinfo, dmi string) (model.CPUStatus, map[string]bool, error) {
	fields := map[string]string{}
	for _, line := range strings.Split(cpuinfo, "\n") {
		if strings.TrimSpace(line) == "" && len(fields) > 0 {
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if ok {
			fields[strings.TrimSpace(strings.ToLower(key))] = strings.TrimSpace(value)
		}
	}

	vendor := fields["vendor_id"]
	if vendor == "" {
		vendor = fields["vendor"]
	}
	family, familyErr := strconv.Atoi(fields["cpu family"])
	modelID, modelErr := strconv.Atoi(fields["model"])
	if vendor == "" || familyErr != nil || modelErr != nil {
		return model.CPUStatus{}, nil, errors.New("CPU vendor, family, or model is unavailable")
	}

	flags := stringSet(fields["flags"] + " " + fields["features"])
	cpu := model.CPUStatus{
		Vendor:         vendor,
		ModelName:      fields["model name"],
		Family:         family,
		ModelID:        modelID,
		UMIPPresent:    flags["umip"],
		CPUIDFaultFlag: flags["cpuid_fault"],
	}

	switch vendor {
	case "GenuineIntel":
		generation := intelGeneration(family, modelID)
		cpu.Generation = fmt.Sprintf("Intel %dth generation", generation)
		cpu.Architecture = fmt.Sprintf("intel-gen%d", generation)
		cpu.Supported = generation >= 4
		cpu.UMIPRequiredOff = generation >= 9
	case "AuthenticAMD":
		zen := amdZenGeneration(family, modelID)
		cpu.SteamDeck = steamDeckEvidence(family, cpu.ModelName, dmi)
		cpu.Generation = fmt.Sprintf("AMD Zen %d", zen)
		cpu.Architecture = fmt.Sprintf("zen%d", zen)
		cpu.Supported = zen >= 1 || cpu.SteamDeck
		cpu.UMIPRequiredOff = zen >= 2 || cpu.SteamDeck
	default:
		cpu.Generation = "Unknown x86-64 CPU"
		cpu.Architecture = "unknown"
	}
	return cpu, flags, nil
}

func classifyKernel(release string) (model.KernelStatus, error) {
	version := strings.SplitN(release, "-", 2)[0]
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return model.KernelStatus{}, fmt.Errorf("unrecognized kernel release %q", release)
	}

	major, err := strconv.Atoi(parts[0])
	if err != nil {
		return model.KernelStatus{}, fmt.Errorf("unrecognized kernel release %q", release)
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return model.KernelStatus{}, fmt.Errorf("unrecognized kernel release %q", release)
	}
	return model.KernelStatus{Release: release, Major: major, Minor: minor, Supported: major > 6 || major == 6 && minor >= 0}, nil
}

func selectPath(cpu model.CPUStatus, kernel model.KernelStatus) model.CompatibilityPath {
	if !cpu.Supported || !kernel.Supported {
		return model.CompatibilityPathNone
	}

	if cpu.Vendor == "GenuineIntel" {
		return model.CompatibilityPathNative
	}
	if cpu.Vendor != "AuthenticAMD" {
		return model.CompatibilityPathNone
	}
	if cpu.SteamDeck {
		return model.CompatibilityPathHypervisor
	}

	zen := generationNumber(cpu.Architecture)
	if zen >= 4 && kernelAtLeast(kernel, 6, 18) && cpu.CPUIDFaultFlag {
		return model.CompatibilityPathNative
	}
	return model.CompatibilityPathHypervisor
}

func (i *Inspector) moduleStatus(ctx context.Context, release, controllerState string) (model.ModuleStatus, error) {
	status := model.ModuleStatus{ControllerState: controllerState}
	if i.VerificationStore != nil {
		outcome, err := i.VerificationStore.Load()
		if outcome.State != model.ModuleVerificationPending && outcome.State != model.ModuleVerificationVerified && outcome.State != model.ModuleVerificationFailed {
			outcome = model.ModuleVerificationOutcome{State: model.ModuleVerificationPending}
		}
		status.VerificationState = outcome.State
		status.VerificationClass = outcome.Classification
		status.VerificationDetail = outcome.Detail
		status.VerificationRemedy = outcome.Remediation
		if err != nil && i.Logger != nil {
			i.Logger.Warn("module verification state could not be read; using pending", "error", err)
		}
	}
	status.EmulationLoaded = moduleLoaded(i.Reader, i.Paths.ModulesRoot, "cpuid_fault_emulation")
	status.KVMLoaded = moduleLoaded(i.Reader, i.Paths.ModulesRoot, "kvm")
	status.KVMAMDLoaded = moduleLoaded(i.Reader, i.Paths.ModulesRoot, "kvm_amd")
	status.KVMBusy = moduleRefCount(i.Reader, i.Paths.ModulesRoot, "kvm_amd") > 0
	status.Lockdown = readLockdown(i.Reader, i.Paths.KernelLockdown)
	if i.Runner != nil {
		output, err := i.Runner.Run(ctx, "modinfo", "-F", "vermagic", "cpuid_fault_emulation")
		if err == nil {
			vermagic := strings.TrimSpace(string(output))
			if vermagic == "" {
				status.InspectionError = "CPUID module inspection failed: modinfo returned an empty vermagic"
				return status, errors.New(status.InspectionError)
			}
			status.EmulationInstalled = true
			status.EmulationCompatible = strings.HasPrefix(vermagic, release+" ") || vermagic == release
			signer, _ := i.Runner.Run(ctx, "modinfo", "-F", "signer", "cpuid_fault_emulation")
			status.Signer = boundedStatusText(string(signer))
			status.SignaturePresent = status.Signer != ""
		} else if !conclusiveModuleMissing(output, err) {
			status.InspectionError = "CPUID module inspection failed: " + boundedStatusText(err.Error())
			return status, errors.New(status.InspectionError)
		}
	}
	if !status.EmulationInstalled || !status.EmulationCompatible {
		status.VerificationState = model.ModuleVerificationPending
		status.VerificationClass = ""
		status.VerificationDetail = ""
		status.VerificationRemedy = ""
		if i.VerificationStore != nil {
			_ = i.VerificationStore.SaveIfChanged(model.ModuleVerificationOutcome{State: model.ModuleVerificationPending})
		}
	}
	return status, nil
}

func (i *Inspector) protonStatus() model.ProtonStatus {
	found := map[string]bool{}
	invalid := map[string]string{}
	for _, root := range i.Paths.SteamRoots {
		entries, err := i.Reader.ReadDir(filepath.Join(root, "compatibilitytools.d"))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			lower := strings.ToLower(name)
			if !entry.IsDir() || !strings.Contains(lower, "linuwux") {
				continue
			}
			if _, err := proton.InspectInstalled(filepath.Join(root, "compatibilitytools.d", name)); err != nil {
				if !found[name] {
					invalid[name] = err.Error()
				}
				continue
			}
			found[name] = true
			delete(invalid, name)
		}
	}

	tools := make([]string, 0, len(found))
	for name := range found {
		tools = append(tools, name)
	}

	sort.Strings(tools)
	invalidTools := make([]model.InvalidProtonTool, 0, len(invalid))
	for name, detail := range invalid {
		invalidTools = append(invalidTools, model.InvalidProtonTool{Name: name, Detail: detail})
	}
	sort.Slice(invalidTools, func(left, right int) bool { return invalidTools[left].Name < invalidTools[right].Name })
	return model.ProtonStatus{Found: len(tools) > 0, Tools: tools, Invalid: invalidTools}
}

func deriveStatus(cpu model.CPUStatus, kernel model.KernelStatus, path model.CompatibilityPath, modules model.ModuleStatus, proton model.ProtonStatus, _ map[string]bool) model.SystemStatus {
	return deriveStatusWithRuntimes(cpu, kernel, path, modules, proton, model.RuntimeStatus{
		State: model.RuntimeStateAbsent,
	}, model.RuntimeStatus{
		State: model.RuntimeStateAbsent,
	}, nil)
}

func deriveStatusWithRuntimes(cpu model.CPUStatus, kernel model.KernelStatus, path model.CompatibilityPath, modules model.ModuleStatus, proton model.ProtonStatus, linuwuxRuntime, artituxRuntime model.RuntimeStatus, _ map[string]bool) model.SystemStatus {
	checks := []model.Check{
		{ID: "cpu", OK: cpu.Supported, Label: "CPU", Detail: cpu.Generation, Remedy: failedRemedy(cpu.Supported, "Requires Intel 4th generation or AMD Ryzen 1st generation or newer.")},
		{ID: "kernel", OK: kernel.Supported, Label: "Linux kernel", Detail: kernel.Release, Remedy: failedRemedy(kernel.Supported, "Upgrade to Linux kernel 6.0 or newer.")},
	}
	umipOK := !cpu.UMIPRequiredOff || !cpu.UMIPPresent
	checks = append(checks, model.Check{ID: "umip", OK: umipOK, Label: "UMIP", Detail: umipDetail(cpu), Remedy: failedRemedy(umipOK, "Add clearcpuid=514 (or clearcpuid=umip) to the kernel command line and reboot.")})

	nativeOK := path != model.CompatibilityPathNative || cpu.CPUIDFaultFlag
	if path == model.CompatibilityPathNative {
		checks = append(checks, model.Check{ID: "cpuid-fault", OK: nativeOK, Label: "Native CPUID faulting", Detail: boolDetail(nativeOK, "advertised by the running kernel", "not advertised by the running kernel"), Remedy: failedRemedy(nativeOK, "Use a kernel that exposes the cpuid_fault CPU flag.")})
	}
	if path == model.CompatibilityPathHypervisor {
		moduleOK := modules.EmulationInstalled && modules.EmulationCompatible && moduleVerificationReady(modules)
		checks = append(checks, model.Check{ID: "emulation-module", OK: moduleOK, Label: "CPUID module", Detail: moduleDetail(modules), Remedy: moduleRemedy(modules, moduleOK)})
	}
	integrationAvailable := proton.Found || linuwuxRuntime.State == model.RuntimeStateAvailable || artituxRuntime.State == model.RuntimeStateAvailable
	checks = append(checks, model.Check{
		ID: "runtime", OK: integrationAvailable, Label: "Launch method availability",
		Detail: launchMethodDetail(proton, linuwuxRuntime, artituxRuntime),
		Remedy: failedRemedy(integrationAvailable, "Open Readiness details and setup to set up patched Proton or follow external runtime installation instructions."),
	})

	aggregate := model.StatusSetupRequired
	if modules.ControllerState == "recovery-required" {
		aggregate = model.StatusRecovery
	} else if !cpu.Supported || !kernel.Supported || path == model.CompatibilityPathNone {
		aggregate = model.StatusUnsupported
	} else if allChecksOK(checks) {
		if path == model.CompatibilityPathNative {
			aggregate = model.StatusNativeReady
		} else {
			aggregate = model.StatusHypervisorReady
		}
	}
	return model.SystemStatus{
		Status: aggregate, Path: path, CPU: cpu, Kernel: kernel, Modules: modules,
		Proton: proton, LinUwUxRuntime: linuwuxRuntime, ArtituxRuntime: artituxRuntime, Checks: checks,
	}
}

func intelGeneration(family, modelID int) int {
	if family != 6 {
		return 0
	}

	models := map[int]int{
		0x2a: 2, 0x2d: 2, 0x3a: 3, 0x3e: 3,
		0x3c: 4, 0x3f: 4, 0x45: 4, 0x46: 4,
		0x3d: 5, 0x47: 5, 0x4f: 5, 0x56: 5,
		0x4e: 6, 0x5e: 6, 0x8e: 7, 0x9e: 9,
		0x66: 8, 0x7d: 10, 0x7e: 10, 0xa5: 10, 0xa6: 10,
		0x8c: 11, 0x8d: 11, 0x97: 12, 0x9a: 12,
		0xb7: 13, 0xba: 13, 0xaa: 14, 0xac: 14, 0xc5: 15, 0xc6: 15,
	}
	return models[modelID]
}

func amdZenGeneration(family, modelID int) int {
	switch family {
	case 23:
		if modelID >= 0x30 {
			return 2
		}
		return 1
	case 25:
		if modelID >= 0x60 {
			return 4
		}
		return 3
	case 26:
		return 5
	default:
		return 0
	}
}

func steamDeckEvidence(family int, modelName, dmi string) bool {
	if family != 23 {
		return false
	}

	evidence := strings.ToLower(modelName + " " + dmi)
	return strings.Contains(evidence, "steam deck") || strings.Contains(evidence, "jupiter") || strings.Contains(evidence, "galileo") || (strings.Contains(evidence, "amd custom apu") && strings.Contains(evidence, "valve"))
}

func moduleLoaded(reader Reader, root, name string) bool {
	_, err := reader.ReadDir(filepath.Join(root, name))
	return err == nil
}

func moduleRefCount(reader Reader, root, name string) int {
	data, err := reader.ReadFile(filepath.Join(root, name, "refcnt"))
	if err != nil {
		return 0
	}

	value, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return value
}

func readOptional(reader Reader, path string) string {
	data, err := reader.ReadFile(path)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(data))
}

func stringSet(value string) map[string]bool {
	result := map[string]bool{}
	for _, item := range strings.Fields(value) {
		result[item] = true
	}

	return result
}

func kernelAtLeast(kernel model.KernelStatus, major, minor int) bool {
	return kernel.Major > major || kernel.Major == major && kernel.Minor >= minor
}

func generationNumber(architecture string) int {
	value := strings.TrimPrefix(architecture, "zen")
	number, _ := strconv.Atoi(value)
	return number
}

func failedRemedy(ok bool, remedy string) string {
	if ok {
		return ""
	}

	return remedy
}

func boolDetail(ok bool, yes, no string) string {
	if ok {
		return yes
	}

	return no
}

func umipDetail(cpu model.CPUStatus) string {
	if !cpu.UMIPRequiredOff {
		return "not required"
	}

	if cpu.UMIPPresent {
		return "enabled and blocking"
	}
	return "disabled as required"
}

func moduleDetail(status model.ModuleStatus) string {
	if !status.EmulationInstalled {
		return "not installed for the running kernel"
	}

	if !status.EmulationCompatible {
		return "installed module does not match the running kernel"
	}
	detail := "installed and compatible"
	if status.SignaturePresent {
		detail += "; signature present (signer metadata is informational)"
	} else {
		detail += "; no module signature metadata reported"
	}
	switch status.VerificationState {
	case model.ModuleVerificationVerified:
		return detail + "; kernel acceptance verified"
	case model.ModuleVerificationFailed:
		if status.VerificationDetail != "" {
			return detail + "; kernel rejected module activation: " + status.VerificationDetail
		}
		return detail + "; module activation failed"
	case model.ModuleVerificationPending:
		if status.VerificationDetail != "" {
			return detail + "; kernel acceptance pending: " + status.VerificationDetail
		}
		return detail + "; kernel acceptance has not been verified"
	}
	if status.EmulationLoaded {
		return detail + "; loaded"
	}
	return detail
}

func moduleVerificationReady(status model.ModuleStatus) bool {
	if status.VerificationState == model.ModuleVerificationVerified {
		return true
	}
	// Preserve the old in-process model contract for callers that do not yet
	// provide a persistence store. Real inspectors always populate a state.
	return status.VerificationState == "" && !status.SigningRequired
}

func moduleRemedy(status model.ModuleStatus, ok bool) string {
	if ok {
		return ""
	}
	if !status.EmulationInstalled {
		return "Install cpuid_fault_emulation through DKMS for the running kernel; the plugin does not install it."
	}
	if !status.EmulationCompatible {
		return "Rebuild or install cpuid_fault_emulation through DKMS for the running kernel; the installed module does not match it."
	}
	if status.VerificationClass == model.ModuleVerificationKeyRejected {
		return "Sign the generated kernel module and enroll or trust its certificate through your distribution's MOK/key mechanism, then run Test module again."
	}
	if status.VerificationState == model.ModuleVerificationFailed {
		return "Run Test module again or retry a managed game; inspect the activation detail if the failure persists."
	}
	return "Run Test module or a managed game to verify whether the kernel accepts cpuid_fault_emulation."
}

func conclusiveModuleMissing(output []byte, err error) bool {
	value := strings.ToLower(strings.TrimSpace(string(output) + " " + err.Error()))
	return value == "" || strings.Contains(value, "module is absent") || strings.Contains(value, "module missing") || strings.Contains(value, "module not found") || strings.Contains(value, "not found") || strings.Contains(value, "no such file")
}

func boundedStatusText(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(value, "\r", " "), "\n", " "))
	value = strings.ToValidUTF8(value, "\uFFFD")
	if len(value) > 4<<10 {
		value = value[:4<<10]
		for !utf8.ValidString(value) {
			value = value[:len(value)-1]
		}
	}
	return value
}

func readLockdown(reader Reader, path string) string {
	if path == "" {
		return "unknown"
	}
	data, err := reader.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	for _, state := range []string{"none", "integrity", "confidentiality"} {
		if strings.Contains(string(data), "["+state+"]") {
			return state
		}
	}
	value := strings.TrimSpace(string(data))
	if value == "none" || value == "integrity" || value == "confidentiality" {
		return value
	}
	return "unknown"
}

func protonDetail(status model.ProtonStatus) string {
	if !status.Found {
		if len(status.Invalid) > 0 {
			return status.Invalid[0].Name + ": " + status.Invalid[0].Detail
		}
		return "no supported build detected"
	}
	return strings.Join(status.Tools, ", ")
}

func launchMethodDetail(proton model.ProtonStatus, linuwuxRuntime, artituxRuntime model.RuntimeStatus) string {
	methods := make([]string, 0, 3)
	if proton.Found {
		methods = append(methods, "Proton: "+strings.Join(proton.Tools, ", "))
	}
	if linuwuxRuntime.State == model.RuntimeStateAvailable {
		methods = append(methods, "LinUwUx runtime installed")
	}
	if artituxRuntime.State == model.RuntimeStateAvailable {
		methods = append(methods, "Artitux runtime installed")
	}
	if len(methods) > 0 {
		return strings.Join(methods, "; ")
	}
	if len(proton.Invalid) > 0 {
		return "Proton: " + protonDetail(proton)
	}
	for _, runtime := range []struct {
		name   string
		status model.RuntimeStatus
	}{
		{"LinUwUx", linuwuxRuntime},
		{"Artitux", artituxRuntime},
	} {
		if runtime.status.State == model.RuntimeStateInvalid && runtime.status.Detail != "" {
			return runtime.name + " runtime: " + runtime.status.Detail
		}
	}
	return "no supported method detected"
}

func allChecksOK(checks []model.Check) bool {
	for _, check := range checks {
		if !check.OK {
			return false
		}
	}
	return true
}
