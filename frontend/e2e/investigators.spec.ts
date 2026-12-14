import { test, expect } from './fixtures';

test('the player sees both investigators with their stats and locations, and the first player', async ({
  page,
}) => {
  await page.goto('/');

  const mandy = page.getByRole('region', { name: 'Mandy Thompson - investigator' });
  await expect(mandy.getByText('Location: Library')).toBeVisible();
  await expect(mandy.getByText('Sanity: 5')).toBeVisible();
  await expect(mandy.getByText('Stamina: 5')).toBeVisible();
  await expect(mandy.getByText('Focus: 2')).toBeVisible();
  await expect(mandy.getByText('Money: $6')).toBeVisible();
  await expect(mandy.getByText('Clues: 4')).toBeVisible();
  await expect(mandy.getByText('Speed 1, Sneak 5, Fight 0, Will 5, Lore 1, Luck 3')).toBeVisible();

  const michael = page.getByRole('region', { name: 'Michael McGlen - investigator' });
  await expect(michael.getByText('Location: River Docks')).toBeVisible();
  await expect(michael.getByText('Sanity: 3')).toBeVisible();
  await expect(michael.getByText('Stamina: 7')).toBeVisible();
  await expect(michael.getByText('Focus: 1')).toBeVisible();
  await expect(michael.getByText('Money: $8')).toBeVisible();
  await expect(michael.getByText('Clues: 0')).toBeVisible();
  await expect(
    michael.getByText('Speed 2, Sneak 4, Fight 3, Will 4, Lore 0, Luck 3'),
  ).toBeVisible();

  await expect(page.getByText('First player: Mandy Thompson')).toBeVisible();
});
