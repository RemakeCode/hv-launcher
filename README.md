# HV Launcher

HV Launcher is a Decky Loader plugin that checks whether your system is ready to run supported HV game releases and manages the hypervisor when required on supported devices.

## Features

- Checks whether your system is ready.
- Guides LinUwUx Proton, UMIP, and CPUID module setup, and detects externally installed LinUwUx and Artitux runtimes.
- Manages only the non-Steam game shortcuts you choose.
- Starts and stops the hypervisor around managed games when required.

## Screenshots

<p align="center">
  <img src=".github/assets/qam.png" alt="HV Launcher in the Decky Loader menu" width="300">
  &nbsp;&nbsp;
  <img src=".github/assets/hv-ready.png" alt="HV Launcher showing a system ready to use the hypervisor" width="300">
</p>

<p align="center">
  <img src=".github/assets/readiness-setup.png" alt="HV Launcher reviewing CPUID module setup requirements" width="900">
</p>

<p align="center">
  <img src=".github/assets/settings.png" alt="HV Launcher shortcut management page" width="900">
</p>

<details>
<summary>More readiness states</summary>

<p align="center">
  <img src=".github/assets/setup-progress.png" alt="HV Launcher installing a Proton archive" width="900">
</p>

| Native support ready | Setup required |
|:---:|:---:|
| <img src=".github/assets/native-ready.png" alt="HV Launcher showing native CPUID support ready" width="300"> | <img src=".github/assets/setup-required.png" alt="HV Launcher showing setup requirements" width="300"> |

| Recovery required | Unsupported system |
|:---:|:---:|
| <img src=".github/assets/recovery-required.png" alt="HV Launcher showing recovery is required" width="300"> | <img src=".github/assets/unsupported.png" alt="HV Launcher showing an unsupported system" width="300"> |

</details>

## Installation

Depending on your system and chosen launch method, you may need:

- A compatible LinUwUx Proton archive that you provide.
- The user-scoped LinUwUx runtime installed using upstream instructions.
- The Artitux runtime installed using upstream instructions.
- The `cpuid_fault_emulation.zip` archive if your system requires the CPUID module.

HV Launcher does not download runtimes or setup archives.

1. Download the latest `hv-launcher-v*.zip` from the [Releases page](https://github.com/RemakeCode/hv-launcher/releases). Do not extract it.
2. Open Decky Loader and go to **Settings → Developer**.
3. Choose **Install Plugin from ZIP** and select the downloaded HV Launcher archive.
4. Open the Quick Access Menu and select **HV Launcher**.
5. If setup is required, open **Readiness details and setup** and select the item you want to configure.
6. When the system is ready, open **Manage shortcuts** and enable the non-Steam game shortcuts you want HV Launcher to manage.

Some setup changes require restarting Steam or rebooting the system before readiness can pass.

## Launch methods

HV Launcher supports **Patched Proton**, **LinUwUx Runtime**, and **Artitux Runtime**. Install the runtimes using the [LinUwUx](https://github.com/brcly/linuwux-runtime#install) or [Artitux](https://github.com/Lumice/artitux#quick-start) instructions, then refresh Readiness.

Select a launch method beside an available shortcut. Runtime methods offer optional settings under **Options**. Disable a managed shortcut to change its method or settings.

## System support

- Intel 4th generation or newer is supported on Linux 6.0 or newer.
- AMD Ryzen Zen 1–3 processors and Steam Deck-class APUs require the CPUID module.
- AMD Ryzen Zen 4 or newer can use built-in kernel support on Linux 6.18 or newer. Earlier supported kernels require the CPUID module.
- Older processors and Linux kernels below 6.0 are not supported.

HV Launcher detects the appropriate method; you do not need to choose one yourself. Systems outside the guided setup paths receive manual instructions.

## Viewing logs

Follow the Decky Loader logs, including messages from HV Launcher, with:

```sh
journalctl -u plugin_loader -f
```

## Disable and uninstall

Turn off management for every game before uninstalling. This restores the launch options saved when management was enabled, replacing any changes made to those options while managed. For shortcuts no longer present in Steam, HV Launcher removes the saved management record.


## Development

Install the frontend dependencies with `npm install`. Use `task build` to build the frontend and backend, `task test` to run their checks, and `task package` to create `package/hv-launcher.zip`.

On Linux, `task dev` builds, deploys a debug-enabled package to Decky, and watches the frontend and backend for changes. It requires Air, npm, flock, rsync, and sudo. `task deploy:dev` deploys an existing build with debugging enabled.
