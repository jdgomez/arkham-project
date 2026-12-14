import { test, expect } from './fixtures';

test('the player moves Mandy one step, ends both movements and reaches Arkham Encounters', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Shift Speed/Sneak right' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Movement' })).toBeVisible();
  await expect(page.getByText('Active investigator: Mandy Thompson')).toBeVisible();
  await expect(page.getByText('Movement points left: 2')).toBeVisible();

  await page.getByRole('button', { name: 'Move to Miskatonic U. Streets' }).click();

  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  await expect(mandy.getByText('Location: Miskatonic U. Streets')).toBeVisible();
  await expect(page.getByText('Movement points left: 1')).toBeVisible();

  await page.getByRole('button', { name: 'End movement' }).click();
  await expect(page.getByText('Active investigator: Michael McGlen')).toBeVisible();
  await expect(page.getByText('Movement points left: 2')).toBeVisible();

  await page.getByRole('button', { name: 'End movement' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Arkham Encounters' })).toBeVisible();
  await expect(mandy.getByText('Location: Miskatonic U. Streets')).toBeVisible();
});
