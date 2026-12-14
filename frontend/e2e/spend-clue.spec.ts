import { test, expect } from './fixtures';

// With the demo seed Mandy draws miskatonic-u-1 and fails its Lore (-2) check with no dice.
test('the player spends a clue after a failed roll and sees the extra die and the new outcome', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'Encounter' }).click();

  await expect(page.getByLabel('Last roll')).toHaveText(
    /Last roll - lore: dice none - 0 successes - Failed/,
  );

  await page.getByRole('button', { name: 'Spend clue' }).click();
  await expect(page.getByLabel('Last roll')).toHaveText(
    /Last roll - lore: dice \d - \d success(es)? - (Passed|Failed)/,
  );
});
