import { test, expect } from './fixtures';

// The demo seed always draws the same cards: Mandy miskatonic-u-1, then Michael merchant-district-2.
test('the player sees each investigator encounter, its text and the recent events', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Arkham Encounters' })).toBeVisible();

  const events = page.getByRole('list', { name: 'Recent events' });
  await page.getByRole('button', { name: 'Encounter' }).click();
  await expect(
    events.getByText(/^Mandy Thompson draws miskatonic-u-1: You find an uncommon book/),
  ).toBeVisible();
  await expect(events.getByText(/^effect not implemented yet: Lore \(-2\) check/)).toBeVisible();

  await page.getByRole('button', { name: 'Encounter' }).click();
  await expect(
    events.getByText(/^Michael McGlen draws merchant-district-2: You notice a piece of wood/),
  ).toBeVisible();
  await expect(
    page.getByRole('heading', { name: 'Turn 1 - Other World Encounters' }),
  ).toBeVisible();

  // The demo seed makes Michael roll a single 6 on his Speed check.
  await expect(page.getByLabel('Last roll')).toHaveText(
    /Last roll - speed: dice 6 - 1 success - Passed/,
  );
});
