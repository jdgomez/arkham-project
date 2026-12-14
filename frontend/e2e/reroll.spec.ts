import { test, expect } from './fixtures';

// With the demo seed Mandy fails her Lore (-2) check at the Library with no
// dice; a clue adds one die (a 1), and Mandy's Investigation re-rolls it.
test('the player uses Mandy re-roll and sees the new dice and outcome', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'Encounter' }).click();
  await page.getByRole('button', { name: 'Spend clue' }).click();
  await expect(page.getByLabel('Last roll')).toHaveText(
    'Last roll - lore: dice 1 - 0 successes - Failed',
  );

  await page.getByRole('button', { name: 'Re-roll failed dice' }).click();

  // The ability is spent for the turn; the new die is shown with its outcome.
  await expect(page.getByRole('button', { name: 'Re-roll failed dice' })).toHaveCount(0);
  await expect(page.getByLabel('Last roll')).toHaveText(
    /Last roll - lore: dice \d - \d success(es)? - (Passed|Failed)/,
  );
});
