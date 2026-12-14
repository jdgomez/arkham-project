<script lang="ts">
  import type { Action } from './generated/engine';

  let {
    actions,
    onaction,
    disabled = false,
  }: { actions: Action[]; onaction: (action: Action) => void; disabled?: boolean } = $props();

  const sliderNames: Record<string, string> = {
    'speed-sneak': 'Speed/Sneak',
    'fight-will': 'Fight/Will',
    'lore-luck': 'Lore/Luck',
  };

  const labelOf = (action: Action) =>
    action.type === 'Shift slider'
      ? `Shift ${sliderNames[action.slider ?? ''] ?? action.slider} ${action.direction}`
      : action.type;
</script>

{#each actions as action (JSON.stringify(action))}
  <button type="button" {disabled} onclick={() => onaction(action)}>{labelOf(action)}</button>
{/each}
