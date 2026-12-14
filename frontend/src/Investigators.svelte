<script lang="ts">
  import type { Area } from './generated/content';
  import type { InvestigatorView } from './generated/engine';

  let {
    investigators,
    board,
    firstPlayer,
  }: { investigators: InvestigatorView[]; board: Area[]; firstPlayer: string } = $props();

  const nameOf = (id: string) => board.find((area) => area.id === id)?.name ?? id;

  const skills = ({ skills: s }: InvestigatorView) =>
    `Speed ${s.speed}, Sneak ${s.sneak}, Fight ${s.fight}, Will ${s.will}, Lore ${s.lore}, Luck ${s.luck}`;
</script>

<p>
  First player: {investigators.find((investigator) => investigator.id === firstPlayer)?.name ??
    firstPlayer}
</p>
<ul aria-label="Investigators">
  {#each investigators as investigator (investigator.id)}
    <li>
      <section aria-labelledby="investigator-{investigator.id}">
        <h3 id="investigator-{investigator.id}">{investigator.name}</h3>
        {#if investigator.id === firstPlayer}
          <p>First player</p>
        {/if}
        <p>Location: {nameOf(investigator.location)}</p>
        <p>Sanity: {investigator.sanity}/{investigator.maxSanity}</p>
        <p>Stamina: {investigator.stamina}/{investigator.maxStamina}</p>
        <p>Focus: {investigator.focus}</p>
        <p>Focus left: {investigator.focusLeft}</p>
        <p>{skills(investigator)}</p>
        <p>Money: ${investigator.money}</p>
        <p>Clues: {investigator.clues}</p>
      </section>
    </li>
  {/each}
</ul>
