import {
  DialogBody,
  DialogButton,
  DialogHeader,
  DialogControlsSection,
  DialogControlsSectionHeader,
  DialogLabel,
  Dropdown,
  Field,
  Focusable,
  NavEntryPositionPreferences,
  Toggle
} from '@decky/ui';
import { Fragment, useCallback, useEffect, useState } from 'react';
import { FaChevronDown, FaChevronUp } from 'react-icons/fa';
import { getConfiguration, getStatus } from '@/api';
import {
  availableModes,
  effectiveGameMode,
  launchModeLabel,
  paramDefinitions,
  selectedRuntimeParams,
  groupShortcutsByManagement,
  isModeAvailable,
  shortcutActionError,
  shortcutStatusText,
  type ParamDefinition
} from '@/shortcut-management/management';
import { logger } from '@/shared/logger';
import { LoadingSpinner } from '@/shared/loading-spinner';
import { disableManagedGame, loadLibraryGames, displayState, enableManagedGame } from '@/steam';
import type { Configuration, Game, LaunchMode, RuntimeParam, RuntimeParamName, SystemStatus } from '@/types';

const EMPTY_CONFIGURATION: Configuration = { version: 1, games: {} };

//language=css
const shortcutManagementStyles = `
  .hv-shortcut-page {
    padding: 54px 2.4vw;
  }

  .hv-shortcut-item {
    border-radius: var(--round-radius-size);
    margin-block-end: 6px;
  }

  .hv-shortcut-page-title {
    margin-block-end: 24px;
  }

  .hv-shortcut-section-title {
    font-size: 14px;
    font-weight: 600;
    text-transform: none;
    margin-block: 24px 12px;
  }

  .hv-shortcut-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    width: 100%;
  }

  .hv-shortcut-name {
    min-width: 0;
  }

  .hv-shortcut-guidance {
    margin-block: 0 8px;
    padding: 12px 14px;
    border-radius: 6px;
    background: rgba(255, 190, 80, 0.1);
  }

  .hv-shortcut-runtime-options {
    margin-block: 4px 20px;
  }

  .hv-shortcut-advanced-options {
    padding-inline-start: 24px;
  }

  .hv-shortcut-summary {
    font-size: 95%;
    opacity: 0.65;
    margin-block-start: 4px;
  }

  .hv-shortcut-error {
    color: #ffb4a9;
    margin-block: 8px;
  }

  .hv-shortcut-actions {
    display: flex;
    align-items: stretch;
    flex-shrink: 0;
    gap: 8px;
  }

  .hv-shortcut-actions > * {
    flex-shrink: 0;
  }

  .hv-shortcut-actions .hv-shortcut-chip {
    width: auto;
    min-width: 0;
    padding: 8px 14px;
  }

  .hv-shortcut-mode {
    width: 220px;
    flex-shrink: 0;
  }

  .hv-shortcut-chip-content {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
  }

  .hv-shortcut-actions .hv-shortcut-options-button {
    min-width: 120px;
  }

  .hv-shortcut-toggle {
    display: flex;
    align-items: center;
    align-self: center;
    flex: 0 0 40px;
  }

  .hv-shortcut-toggle > * {
    width: 40px;
    flex-shrink: 0;
  }

  .hv-shortcut-empty {
    margin-block-start: 8px;
  }

  .hv-shortcut-params {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .hv-shortcut-param {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 10px 14px;
    border-radius: 6px;
    background: rgba(255, 255, 255, 0.035);
  }

  .hv-shortcut-param:hover {
    background: rgba(255, 255, 255, 0.10);
  }

  .hv-shortcut-param:has(.gpfocus, :focus-visible) {
    background: rgba(255, 255, 255, 0.14);
    box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.65);
  }

  .hv-shortcut-param > span {
    min-width: 0;
    overflow-wrap: anywhere;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
  }

  .hv-shortcut-param-name {
    min-width: 140px;
  }

  .hv-shortcut-param-key {
    opacity: 0.55;
    font-size: 85%;
  }

  .hv-shortcut-param-switch {
    margin-inline-start: 12px;
  }

  .hv-shortcut-param-switch {
    width: 40px;
    flex-shrink: 0;
  }

`;

export function ShortcutManagementPage() {
  const [status, setStatus] = useState<SystemStatus>();
  const [games, setGames] = useState<Game[]>([]);
  const [busy, setBusy] = useState<string>();
  const [error, setError] = useState('');
  const [configuration, setConfiguration] = useState<Configuration>(EMPTY_CONFIGURATION);
  const [selections, setSelections] = useState<Record<string, LaunchMode>>({});
  const [params, setParams] = useState<Record<string, Partial<Record<string, RuntimeParam['value']>>>>({});
  const [openRuntimeOptionsAppId, setOpenRuntimeOptionsAppId] = useState<string>();

  const updateGamesFromSteam = useCallback((configuration: Configuration) => {
    setGames(loadLibraryGames(configuration));
  }, []);

  const reloadBackendAndLibrary = useCallback(async () => {
    try {
      const [nextStatus, configuration] = await Promise.all([getStatus(), getConfiguration()]);
      setConfiguration(configuration);
      setStatus(nextStatus);
      updateGamesFromSteam(configuration);
      setError('');
    } catch (reason) {
      logger.error('Failed to refresh Shortcut management', reason);
      setError(reason instanceof Error ? reason.message : String(reason));
    }
  }, [updateGamesFromSteam]);

  useEffect(() => {
    void reloadBackendAndLibrary();
  }, [reloadBackendAndLibrary]);

  const defaultMode = status ? (availableModes(status)[0] ?? 'proton') : 'proton';
  const modes: LaunchMode[] = ['linuwux-runtime', 'proton', 'artitux-runtime'];
  const methodOptions = modes.map((mode) => ({
    data: mode,
    label: `${launchModeLabel(mode)}${status && isModeAvailable(status, mode) ? '' : ' · setup required'}`
  }));

  const toggle = async (game: Game, enabled: boolean) => {
    if (!status || busy !== undefined) return;
    setBusy(game.appId);
    setError('');
    try {
      const mode = selections[game.appId] ?? defaultMode;
      if (enabled && !isModeAvailable(status, mode)) {
        throw new Error(`${launchModeLabel(mode)} setup is required before enabling this shortcut.`);
      }
      if (enabled) {
        const definitions = paramDefinitions(mode);
        await enableManagedGame(game, mode, selectedRuntimeParams(definitions, params[game.appId] ?? {}));
      } else {
        await disableManagedGame(game);
        setSelections((current) => {
          const next = { ...current };
          delete next[game.appId];
          return next;
        });
        setParams((current) => {
          const next = { ...current };
          delete next[game.appId];
          return next;
        });
      }
      await reloadBackendAndLibrary();
    } catch (reason) {
      logger.error(`Failed to ${enabled ? 'enable' : 'disable'} ${game.name}`, reason);
      setError(shortcutActionError(game, enabled, reason));
    } finally {
      setBusy(undefined);
    }
  };

  const changeMode = (game: Game, mode: LaunchMode) => {
    if (!status || game.enabled || busy !== undefined) return;
    if (mode === (selections[game.appId] ?? defaultMode)) return;
    if (!isModeAvailable(status, mode)) {
      setError(`${launchModeLabel(mode)} setup is required before it can be selected.`);
      return;
    }
    setError('');
    setOpenRuntimeOptionsAppId(undefined);
    setSelections((current) => ({ ...current, [game.appId]: mode }));
    setParams((current) => ({ ...current, [game.appId]: {} }));
  };

  const changeParam = (appId: string, param: RuntimeParamName, value?: RuntimeParam['value']) => {
    setParams((current) => {
      const selectedParams = { ...(current[appId] ?? {}) };
      if (value === undefined) {
        delete selectedParams[param];
      } else {
        selectedParams[param] = value;
      }
      return { ...current, [appId]: selectedParams };
    });
  };

  const renderParam = (appId: string, definition: ParamDefinition, values: Partial<Record<string, RuntimeParam['value']>>) => {
    const value = values[definition.name];
    return (
      <div key={definition.name} className='hv-shortcut-param'>
        <span title={definition.description}>
          <span className='hv-shortcut-param-name'>{definition.label}</span>
          <span className='hv-shortcut-param-key'>{definition.name} — {definition.description}</span>
        </span>
        <div className='hv-shortcut-param-switch'>
          <Toggle
            value={value !== undefined}
            disabled={busy !== undefined}
            onChange={(enabled) => changeParam(appId, definition.name, enabled ? definition.value : undefined)}
          />
        </div>
      </div>
    );
  };

  const sections = groupShortcutsByManagement(games);

  const renderManagedRow = (game: Game) => {
    if (!status) return null;
    const mode = effectiveGameMode(configuration, game.appId);
    const savedParams = configuration.games[game.appId]?.params ?? [];
    const description = shortcutStatusText(game, displayState(game.appId), busy === game.appId);

    return (
      <Field key={game.appId} className='hv-shortcut-item' childrenLayout='below' childrenContainerWidth='max'>
        <div className='hv-shortcut-header'>
          <div className='hv-shortcut-name'>
            {game.name}
            <div className='hv-shortcut-summary'>
              {launchModeLabel(mode)}
              {mode !== 'proton' &&
                savedParams.length > 0 &&
                `: ${savedParams.map((param) => `${param.name}=${param.value}`).join(', ')}`}
            </div>
            {description && <div className='hv-shortcut-summary'>{description}</div>}
            {!isModeAvailable(status, mode) && (
              <div className='hv-shortcut-summary'>Selected method requires setup.</div>
            )}
          </div>
          <div className='hv-shortcut-actions'>
            <div className='hv-shortcut-mode'>
              <Dropdown menuLabel='Launch method' rgOptions={methodOptions} selectedOption={mode} disabled />
            </div>
            <div className='hv-shortcut-toggle'>
              <Toggle value={true} disabled={busy !== undefined} onChange={(enabled) => void toggle(game, enabled)} />
            </div>
          </div>
        </div>
      </Field>
    );
  };

  const renderAvailableRow = (game: Game) => {
    if (!status) return null;
    const selected = selections[game.appId] ?? defaultMode;
    const selectedParams = params[game.appId] ?? {};
    const definitions = paramDefinitions(selected);
    const enabledParamCount = definitions.filter((definition) => selectedParams[definition.name] !== undefined).length;
    const available = isModeAvailable(status, selected);
    const description = shortcutStatusText(game, displayState(game.appId), busy === game.appId);
    const runtimeOptionsOpen = openRuntimeOptionsAppId === game.appId;
    return (
      <Fragment key={game.appId}>
      <Field
        className='hv-shortcut-item'
        childrenLayout='below'
        childrenContainerWidth='max'
        focusable={false}
      >
        <Focusable noFocusRing flow-children='column'>
          <div className='hv-shortcut-header'>
            <div className='hv-shortcut-name'>
              {game.name}
              <div className='hv-shortcut-summary'>
                {launchModeLabel(selected)}
                {enabledParamCount > 0 && ` · ${enabledParamCount} option${enabledParamCount === 1 ? '' : 's'} selected`}
              </div>
              {description && <div className='hv-shortcut-summary'>{description}</div>}
              {!available && <div className='hv-shortcut-summary'>Selected method requires setup.</div>}
            </div>
            <Focusable
              className='hv-shortcut-actions'
              noFocusRing
              flow-children='row'
              navEntryPreferPosition={NavEntryPositionPreferences.MAINTAIN_X}
            >
              <div className='hv-shortcut-mode'>
                <Dropdown
                  menuLabel='Launch method'
                  rgOptions={methodOptions}
                  selectedOption={selected}
                  disabled={busy !== undefined || game.missing}
                  onChange={(option) => changeMode(game, String(option.data) as LaunchMode)}
                />
              </div>
              {definitions.length > 0 && (
                <DialogButton className='hv-shortcut-chip hv-shortcut-options-button' disabled={busy !== undefined}
                  onClick={() => setOpenRuntimeOptionsAppId(runtimeOptionsOpen ? undefined : game.appId)}>
                  <span className='hv-shortcut-chip-content'>Options {runtimeOptionsOpen ? <FaChevronUp /> : <FaChevronDown />}</span>
                </DialogButton>
              )}
              <div className='hv-shortcut-toggle'>
                <Toggle
                  value={false}
                  disabled={busy !== undefined || !available}
                  onChange={(enabled) => void toggle(game, enabled)}
                />
              </div>
            </Focusable>
          </div>
        </Focusable>
      </Field>
          {definitions.length > 0 && runtimeOptionsOpen && (
            <>
              <div className='hv-shortcut-runtime-options'>
                <DialogLabel className='hv-shortcut-guidance'>
                  Only change these options if the game’s compatibility instructions require them.
                </DialogLabel>
                {runtimeOptionsOpen && (
                  <div className='hv-shortcut-advanced-options'>
                    <Focusable
                      className='hv-shortcut-params'
                      noFocusRing
                      flow-children='column'
                      navEntryPreferPosition={NavEntryPositionPreferences.MAINTAIN_X}
                    >
                      {definitions.map((definition) => renderParam(game.appId, definition, selectedParams))}
                    </Focusable>
                  </div>
                )}
              </div>
            </>
          )}
      </Fragment>
    );
  };

  return (
    <>
      <style>{shortcutManagementStyles}</style>
      <DialogBody className='hv-shortcut-page'>
        <DialogHeader className='hv-shortcut-page-title'>Shortcut management</DialogHeader>
        {error && (
          <Field label='Shortcut management needs attention' description={error} className='hv-shortcut-error' />
        )}
        {!status ? (
          !error && <LoadingSpinner />
        ) : (
          <>
            {status.status !== 'hypervisor-ready' && status.status !== 'native-ready' && (
              <Field
                label='Readiness'
                description='Readiness affects game launch, not shortcut configuration.'
              />
            )}
            <DialogControlsSection>
              <DialogControlsSectionHeader className='hv-shortcut-section-title'>
                Managed
              </DialogControlsSectionHeader>
              {sections.managed.length > 0 ? (
                sections.managed.map(renderManagedRow)
              ) : (
                <DialogLabel className='hv-shortcut-empty'>No managed shortcuts.</DialogLabel>
              )}
            </DialogControlsSection>

            <DialogControlsSection>
              <DialogControlsSectionHeader className='hv-shortcut-section-title'>
                Available
              </DialogControlsSectionHeader>
              {sections.available.length > 0 ? (
                sections.available.map(renderAvailableRow)
              ) : (
                <DialogLabel>No available installed shortcuts.</DialogLabel>
              )}
            </DialogControlsSection>
          </>
        )}
      </DialogBody>
    </>
  );
}
