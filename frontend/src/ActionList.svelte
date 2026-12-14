<script lang="ts">
  import type { Area } from './generated/content';
  import type { Action } from './generated/engine';

  let {
    actions,
    board = [],
    onaction,
    disabled = false,
  }: {
    actions: Action[];
    board?: Area[];
    onaction: (action: Action) => void;
    disabled?: boolean;
  } = $props();

  const sliderNames = { speedSneak: 'Speed/Sneak', fightWill: 'Fight/Will', loreLuck: 'Lore/Luck' };

  function label(action: Action): string {
    if (action.type === 'Move')
      return `Move to ${board.find((area) => area.id === action.to)?.name ?? action.to}`;
    if (action.type !== 'Move slider') return action.type;
    return `Move ${sliderNames[action.slider as keyof typeof sliderNames]} ${action.direction}`;
  }
</script>

{#each actions as action (JSON.stringify(action))}
  <button type="button" {disabled} onclick={() => onaction(action)}>{label(action)}</button>
{/each}
