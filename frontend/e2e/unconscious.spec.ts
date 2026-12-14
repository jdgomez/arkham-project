import { test, expect } from './fixtures';

// On the demo seed Mandy, standing still in the Library, reaches 0 Sanity on turn 24 with 4 clues.
test('the player sees Mandy driven insane, with her new values', async ({ page }) => {
  test.setTimeout(120_000);
  await page.goto('/');
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click();
  const turnHeading = (turn: number, phase: string) =>
    page.getByRole('heading', { name: `Turn ${turn} - ${phase}` });

  for (let turn = 1; turn <= 23; turn++) {
    await click('Done');
    await click('Done');
    await expect(turnHeading(turn, 'Movement')).toBeVisible();
    await click('End movement');
    await click('End movement');
    await click('Draw encounter');
    await click('Draw encounter');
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

  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  await expect(mandy.getByText('Sanity: 1/5')).toBeVisible();
  await expect(mandy.getByText('Clues: 4')).toBeVisible();

  await click('Draw encounter');
  const events = page.getByRole('list', { name: 'Recent events' });
  await expect(events.getByText('Mandy Thompson: driven insane')).toBeVisible();
  await expect(mandy.getByText('Sanity: 1/5')).toBeVisible();
  await expect(mandy.getByText('Clues: 2')).toBeVisible();
});
