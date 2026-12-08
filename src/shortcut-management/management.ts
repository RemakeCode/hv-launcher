import type {
  Configuration,
  DisplayState,
  Game,
  LaunchMode,
  RuntimeParam,
  RuntimeParamName,
  RuntimeStatus,
  SystemStatus
} from '@/types';

export interface ShortcutSections {
  managed: Game[];
  available: Game[];
}

export function shouldShowShortcutManagement(
  status: Pick<SystemStatus, 'path'> & {
    linuwuxRuntime?: Pick<RuntimeStatus, 'state'>;
    artitux?: Pick<RuntimeStatus, 'state'>;
  },
  configuration: Configuration
): boolean {
  return (
    status.path === 'hypervisor' ||
    status.linuwuxRuntime?.state === 'available' ||
    status.artitux?.state === 'available' ||
    Object.values(configuration.games).some((game) => game.shortcut)
  );
}

export function effectiveGameMode(configuration: Configuration, appId: string): LaunchMode {
  return configuration.games[appId]?.mode ?? 'proton';
}

export function availableModes(status: SystemStatus): LaunchMode[] {
  return (['proton', 'linuwux-runtime', 'artitux-runtime'] as const).filter((mode) =>
    isModeAvailable(status, mode)
  );
}

export function isModeAvailable(status: SystemStatus, mode: LaunchMode): boolean {
  switch (mode) {
    case 'proton':
      return status.proton.found;
    case 'linuwux-runtime':
      return status.linuwuxRuntime?.state === 'available';
    case 'artitux-runtime':
      return status.artitux?.state === 'available';
  }
}

export function launchModeLabel(mode: LaunchMode): string {
  return {
    proton: 'Patched Proton',
    'linuwux-runtime': 'LinUwUx Runtime',
    'artitux-runtime': 'Artitux Runtime'
  }[mode];
}

export interface ParamDefinition {
  name: RuntimeParamName;
  label: string;
  value: RuntimeParam['value'];
  description: string;
}

export const LINUWUX_PARAMS: ParamDefinition[] = [
  { name: 'PROTON_AVX', label: 'Force AVX', value: 1, description: 'Enables AVX flags in the runtime’s applicable CPU profile.' },
  { name: 'LINUWUX_SYSCALL_HACK', label: 'Syscall hack', value: 1, description: 'Enables the direct syscall workaround required by some games.' },
  { name: 'LINUWUX_LEGACY_PROFILE', label: 'Legacy profile', value: 1, description: 'Uses the legacy CPU profile and selector-dispatch handling.' },
  { name: 'LINUWUX_WIN32U_FREE_GUARD', label: 'win32u free guard', value: 1, description: 'Protects against duplicate memory frees in win32u.' }
];

export const ARTITUX_PARAMS: ParamDefinition[] = [
  { name: 'ARTITUX_CPU_CAP', label: 'CPU cap', value: 0, description: 'Shows Wine all CPUs instead of exactly 16.' },
  { name: 'ARTITUX_STEAM_IDS', label: 'Steam IDs', value: 0, description: 'Turns off Steam app-ID handling.' },
  { name: 'ARTITUX_WIN32U_FREE_GUARD', label: 'win32u free guard', value: 1, description: 'Guards against a duplicate free in win32u.' },
];

export function paramDefinitions(mode: LaunchMode): ParamDefinition[] {
  switch (mode) {
    case 'linuwux-runtime':
      return LINUWUX_PARAMS;
    case 'artitux-runtime':
      return ARTITUX_PARAMS;
    default:
      return [];
  }
}

export function selectedRuntimeParams(
  definitions: ParamDefinition[],
  values: Partial<Record<string, RuntimeParam['value']>>
): RuntimeParam[] {
  const params: RuntimeParam[] = [];
  for (const definition of definitions) {
    const value = values[definition.name];
    if (value === undefined) continue;
    params.push({ name: definition.name, value });
  }
  return params;
}

export function groupShortcutsByManagement(games: Game[]): ShortcutSections {
  const shortcuts = games.filter((game) => game.shortcut).sort((left, right) => left.name.localeCompare(right.name));
  return {
    managed: shortcuts.filter((game) => game.enabled),
    available: shortcuts.filter((game) => !game.enabled)
  };
}

export function shortcutStatusText(game: Game, state: DisplayState, updating: boolean): string | undefined {
  const details: string[] = [];
  if (state !== 'idle') details.push(state[0].toUpperCase() + state.slice(1));
  if (updating) details.push('Updating…');
  if (game.missing) details.push('Missing from Steam');
  return details.length > 0 ? details.join(' · ') : undefined;
}

function errorMessage(reason: unknown): string {
  return reason instanceof Error ? reason.message : String(reason);
}

export function readinessError(reason: unknown): string {
  return errorMessage(reason);
}

export function shortcutActionError(game: Game, enabled: boolean, reason: unknown): string {
  return `Failed to ${enabled ? 'enable' : 'disable'} “${game.name}”: ${errorMessage(reason)}`;
}
