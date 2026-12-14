<script lang="ts">
  import Board from './Board.svelte';
  import Investigators from './Investigators.svelte';
  import ActionList from './ActionList.svelte';
  import LastCheck from './LastCheck.svelte';
  import ChoicePrompt from './ChoicePrompt.svelte';
  import { fetchGame, sendAction } from './api';
  import { DemoGameID, type Action, type PlayerView } from './generated/engine';

  let view = $state<PlayerView>();
  let error = $state<Error>();
  // One request at a time: the Actions stay disabled until the answer arrives, so a late response never overwrites a newer one.
  let pending = $state(false);

  fetchGame(DemoGameID).then(show, fail);

  function show(next: PlayerView) {
    view = next;
    error = undefined;
  }

  function fail(cause: Error) {
    error = cause;
  }

  function act(action: Action) {
    pending = true;
    sendAction(DemoGameID, action)
      .then(show, fail)
      .finally(() => (pending = false));
  }
</script>

{#if error}
  <p role="alert">{error.message}</p>
{/if}
{#if view}
  <h1>Turn {view.turn} - {view.phase}</h1>
  <p>Ancient One: {view.ancientOne.name}</p>
  {#if view.active}
    {@const active = view.investigators.find((i) => i.id === view?.active)}
    <p>Active investigator: {active?.name}</p>
    {#if view.phase === 'Movement'}
      <p>Movement points left: {active?.movesLeft}</p>
    {/if}
  {/if}
  <Board board={view.board} investigators={view.investigators} />
  <Investigators
    investigators={view.investigators}
    board={view.board}
    firstPlayer={view.firstPlayer}
  />
  {#if view.events.length > 0}
    <h2>Recent events</h2>
    <ul aria-label="Recent events">
      {#each view.events as event, i (i)}
        <li>{event}</li>
      {/each}
    </ul>
  {/if}
  {#if view.lastCheck}
    {@const rolled = view.lastCheck}
    <LastCheck
      check={rolled}
      investigatorName={view.investigators.find((i) => i.id === rolled.investigator)?.name ??
        rolled.investigator}
    />
  {/if}
  {#if view.choice}
    {@const decision = view.choice}
    <ChoicePrompt
      choice={decision}
      investigatorName={view.investigators.find((i) => i.id === decision.investigator)?.name ??
        decision.investigator}
    />
  {/if}
  <ActionList
    actions={view.availableActions}
    areaNames={Object.fromEntries(view.board.map((area) => [area.id, area.name]))}
    onaction={act}
    disabled={pending}
  />
{:else if !error}
  <p>Loading...</p>
{/if}
