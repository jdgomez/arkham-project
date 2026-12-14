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
  await expect(events.getByText(/^effect not implemented yet/)).toHaveCount(0);
  await expect(michael.getByText('Sanity: 3/3')).toBeVisible();
});

test('the player sees the dice, the successes and the outcome of Michael skill check', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'Draw encounter' }).click();
  await expect(page.getByRole('region', { name: 'Last skill check' })).toHaveCount(0);

  await page.getByRole('button', { name: 'Draw encounter' }).click();
  const check = page.getByRole('region', { name: 'Last skill check' });
  await expect(check.getByText('Michael McGlen: Will check')).toBeVisible();
  await expect(check.getByText('Dice: 5 5 2 6 2')).toBeVisible();
  await expect(check.getByText('Successes: 3')).toBeVisible();
  await expect(check.getByText('Passed')).toBeVisible();

  // The roll stays visible after later Actions, until the next check.
  await page.getByRole('button', { name: 'End phase' }).click();
  await expect(check.getByText('Dice: 5 5 2 6 2')).toBeVisible();
});
