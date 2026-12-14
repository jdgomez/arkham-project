<script lang="ts">
  import type { Area } from './generated/content';
  import type { InvestigatorView } from './generated/engine';

  let {
    board,
    investigators,
    firstPlayer,
  }: { board: Area[]; investigators: InvestigatorView[]; firstPlayer: string } = $props();

  const nameOf = (id: string) => board.find((area) => area.id === id)?.name ?? id;
  const first = $derived(investigators.find((investigator) => investigator.id === firstPlayer));
</script>

{#if first}
  <p>First player: {first.name}</p>
{/if}
<ul aria-label="Investigators">
  {#each investigators as investigator (investigator.id)}
    {@const skills = investigator.skills}
    <li>
      <section aria-labelledby="investigator-{investigator.id}">
        <h3 id="investigator-{investigator.id}">{investigator.name} - investigator</h3>
        <p>Location: {nameOf(investigator.location)}</p>
        <p>Sanity: {investigator.sanity}</p>
        <p>Stamina: {investigator.stamina}</p>
        <p>Focus: {investigator.focus}</p>
        <p>Money: ${investigator.money}</p>
        <p>Clues: {investigator.clues}</p>
        <p>
          Speed {skills.speed}, Sneak {skills.sneak}, Fight {skills.fight}, Will {skills.will}, Lore
          {skills.lore}, Luck {skills.luck}
        </p>
      </section>
    </li>
  {/each}
</ul>
