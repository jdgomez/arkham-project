<script lang="ts">
  import type { Choice } from './generated/engine';

  let { choice, investigatorName }: { choice: Choice; investigatorName: string } = $props();
</script>

<section aria-label="Choice">
  <h2>Choice</h2>
  <p>{investigatorName} decides</p>
  <p>{choice.text}</p>
  <p>{choice.cost > 0 ? `Accepting costs $${choice.cost}` : 'Accepting is free'}</p>
</section>
