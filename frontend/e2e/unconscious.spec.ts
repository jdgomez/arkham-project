import { test, expect } from './fixtures';

// On the demo seed Michael's Speed check at the River Docks fails on turns 2, 9 and 11 and each time he
// keeps the roll and loses 1 Sanity; on turn 11 his last Sanity goes and he is driven insane.
test('the player sees Michael driven insane, with his new values', async ({ page }) => {
  test.setTimeout(120_000);
  await page.goto('/');
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click();
  const turnHeading = (turn: number, phase: string) =>
    page.getByRole('heading', { name: `Turn ${turn} - ${phase}` });

  for (let turn = 1; turn <= 10; turn++) {
    await click('Done');
    await click('Done');
    await expect(turnHeading(turn, 'Movement')).toBeVisible();
    await click('End movement');
    await click('End movement');
    await click('Draw encounter');
    if (turn === 1) await click('Draw encounter');
    if (turn === 2) {
      await click('Keep roll');
      await click('Draw encounter');
      await click('Decline');
    }
    if (turn === 9) await click('Keep roll');
    await expect(turnHeading(turn, 'Other World Encounters')).toBeVisible();
    await click('End phase');
    await click('End phase');
    await expect(turnHeading(turn + 1, 'Upkeep')).toBeVisible();
  }
  await click('Done');
  await click('Done');
  await click('End movement');
  await click('End movement');
  await click('Draw encounter');

  const michael = page.getByRole('region', { name: 'Michael McGlen', exact: true });
  await expect(michael.getByText('Sanity: 1/3')).toBeVisible();

  await click('Keep roll');
  const events = page.getByRole('list', { name: 'Recent events' });
  await expect(events.getByText('Michael McGlen: driven insane')).toBeVisible();
  await expect(michael.getByText('Sanity: 1/3')).toBeVisible();
  await expect(michael.getByText('Clues: 0')).toBeVisible();
});
