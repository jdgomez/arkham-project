<script lang="ts">
  import type { Action } from './generated/engine';

  let {
    actions,
    onaction,
    disabled = false,
    areaNames = {},
  }: {
    actions: Action[];
    onaction: (action: Action) => void;
    disabled?: boolean;
    areaNames?: Record<string, string>;
  } = $props();

  const sliderNames: Record<string, string> = {
    'speed-sneak': 'Speed/Sneak',
    'fight-will': 'Fight/Will',
    'lore-luck': 'Lore/Luck',
  };

  function labelOf(action: Action): string {
    if (action.type === 'Shift slider') {
      return `Shift ${sliderNames[action.slider ?? ''] ?? action.slider} ${action.direction}`;
    }
    if (action.type === 'Move') {
      return `Move to ${areaNames[action.to ?? ''] ?? action.to}`;
    }
    return action.type;
  }
</script>

{#each actions as action (JSON.stringify(action))}
  <button type="button" {disabled} onclick={() => onaction(action)}>{labelOf(action)}</button>
{/each}
