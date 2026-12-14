import { test, expect } from './fixtures';

test('the player opens the app and sees both investigators and the first player', async ({
  page,
}) => {
  await page.goto('/');

  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  await expect(mandy.getByText('Location: Library')).toBeVisible();
  await expect(mandy.getByText('Sanity: 5/5')).toBeVisible();
  await expect(mandy.getByText('Stamina: 5/5')).toBeVisible();
  await expect(mandy.getByText('Focus: 2')).toBeVisible();
  await expect(mandy.getByText('Money: $6')).toBeVisible();
  await expect(mandy.getByText('Clues: 4')).toBeVisible();
  await expect(mandy.getByText('First player', { exact: true })).toBeVisible();

  const michael = page.getByRole('region', { name: 'Michael McGlen', exact: true });
  await expect(michael.getByText('Location: River Docks')).toBeVisible();
  await expect(michael.getByText('Sanity: 3/3')).toBeVisible();
  await expect(michael.getByText('Stamina: 7/7')).toBeVisible();
  await expect(michael.getByText('Focus: 1')).toBeVisible();
  await expect(michael.getByText('Money: $8')).toBeVisible();
  await expect(michael.getByText('Clues: 0')).toBeVisible();
  await expect(michael.getByText('First player', { exact: true })).toHaveCount(0);

  await expect(page.getByText('First player: Mandy Thompson')).toBeVisible();
});
