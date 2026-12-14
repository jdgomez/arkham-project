import { test, expect } from './fixtures';

test('the player shifts a slider and is Done for each investigator, then Movement starts', async ({
  page,
}) => {
  await page.goto('/');
  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  await expect(page.getByText('Active investigator: Mandy Thompson')).toBeVisible();
  await expect(mandy.getByText('Focus left: 2')).toBeVisible();
  await expect(mandy.getByText('Speed 1,')).toBeVisible();

  await page.getByRole('button', { name: 'Shift Speed/Sneak right' }).click();

  await expect(mandy.getByText('Speed 2, Sneak 4')).toBeVisible();
  await expect(mandy.getByText('Focus left: 1')).toBeVisible();

  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByText('Active investigator: Michael McGlen')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Upkeep' })).toBeVisible();

  await page.getByRole('button', { name: 'Done' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Movement' })).toBeVisible();
  await expect(mandy.getByText('Speed 2, Sneak 4')).toBeVisible();
});
