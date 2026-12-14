import { test, expect } from './fixtures';

test('the player sees each investigator encounter text, the applied changes and the recent events', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await expect(page.getByRole('heading', { name: 'Turn 1 - Arkham Encounters' })).toBeVisible();

  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  const michael = page.getByRole('region', { name: 'Michael McGlen', exact: true });
  const events = page.getByRole('list', { name: 'Recent events' });

  await page.getByRole('button', { name: 'Draw encounter' }).click();
  await expect(events.getByText('Mandy Thompson draws: A book in a dark corner')).toBeVisible();
  await expect(events.getByText('Mandy Thompson: lose 1 Sanity')).toBeVisible();
  await expect(mandy.getByText('Sanity: 4/5')).toBeVisible();

  await page.getByRole('button', { name: 'Draw encounter' }).click();
  await expect(events.getByText('Mandy Thompson draws')).toHaveCount(0);
  await expect(events.getByText('Michael McGlen draws: As you gaze at the waves')).toBeVisible();
  await expect(
    events.getByText(/^effect not implemented yet: As you gaze at the waves/),
  ).toBeVisible();
  await expect(michael.getByText('Sanity: 3/3')).toBeVisible();
});
