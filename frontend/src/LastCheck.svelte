<script lang="ts">
  import type { CheckRecord } from './generated/engine';

  let { check, investigatorName }: { check: CheckRecord; investigatorName: string } = $props();

  const skill = $derived(`${check.skill.charAt(0).toUpperCase()}${check.skill.slice(1)}`);
</script>

<section aria-label="Last skill check">
  <h2>Last skill check</h2>
  <p>{investigatorName}: {skill} check</p>
  <p>Dice: {check.dice.length > 0 ? check.dice.join(' ') : 'none'}</p>
  <p>Successes: {check.successes}</p>
  <p>{check.passed ? 'Passed' : 'Failed'}</p>
</section>
