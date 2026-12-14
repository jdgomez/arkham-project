import { test, expect } from './fixtures';

test('the player ends phases until the next turn starts', async ({ page }) => {
  await page.goto('/');

  // Upkeep and Movement are closed by each investigator in turn; the other phases still end with "End phase".
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Movement' })).toBeVisible();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Arkham Encounters' })).toBeVisible();

  const phases = ['Other World Encounters', 'Mythos'];
  const headings = [...phases.map((phase) => `Turn 1 - ${phase}`), 'Turn 2 - Upkeep'];
  for (const heading of headings) {
    await page.getByRole('button', { name: 'End phase' }).click();
    await expect(page.getByRole('heading', { name: heading })).toBeVisible();
  }
});

test('the player shifts a slider in Upkeep and finishes each investigator', async ({ page }) => {
  await page.goto('/');

  const mandy = page.getByRole('region', { name: 'Mandy Thompson - investigator' });
  await page.getByRole('button', { name: 'Move Fight/Will right' }).click();
  await expect(mandy.getByText('Fight 1, Will 4')).toBeVisible();
  await page.getByRole('button', { name: 'Done' }).click();

  const michael = page.getByRole('region', { name: 'Michael McGlen - investigator' });
  await page.getByRole('button', { name: 'Move Fight/Will right' }).click();
  await expect(michael.getByText('Fight 4, Will 3')).toBeVisible();
  await page.getByRole('button', { name: 'Done' }).click();

  await expect(page.getByRole('heading', { name: 'Turn 1 - Movement' })).toBeVisible();
});
