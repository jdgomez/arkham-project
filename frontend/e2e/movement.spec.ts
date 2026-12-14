import { test, expect } from './fixtures';

test('the player moves Mandy one step and ends both movements', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Movement' })).toBeVisible();

  const mandy = page.getByRole('region', { name: 'Mandy Thompson - investigator' });
  await expect(mandy.getByText('Location: Library')).toBeVisible();
  await page.getByRole('button', { name: 'Move to Miskatonic U. Streets' }).click();
  await expect(mandy.getByText('Location: Miskatonic U. Streets')).toBeVisible();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();

  await expect(page.getByRole('heading', { name: 'Turn 1 - Arkham Encounters' })).toBeVisible();
  await expect(mandy.getByText('Location: Miskatonic U. Streets')).toBeVisible();
});
