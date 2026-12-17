import { test, expect } from './fixtures';
import type { Page } from '@playwright/test';

// Plays the turns before the last one completely, then the last one up to the draws of its Arkham Encounters.
// The demo game is seeded, so Mandy draws miskatonic-u-5 in turn 1 and miskatonic-u-3 (late fees) in turn 2.
async function playTurnUntilMandyChoice(page: Page, turns: number) {
  for (let turn = 1; turn < turns; turn++) {
    await page.getByRole('button', { name: 'Done' }).click();
    await page.getByRole('button', { name: 'Done' }).click();
    await page.getByRole('button', { name: 'End movement' }).click();
    await page.getByRole('button', { name: 'End movement' }).click();
    await page.getByRole('button', { name: 'Draw encounter' }).click();
    await page.getByRole('button', { name: 'Draw encounter' }).click();
    await page.getByRole('button', { name: 'End phase' }).click();
    await page.getByRole('button', { name: 'End phase' }).click();
  }
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'Draw encounter' }).click();
  // Michael draws first in turn 2 and his check fails: he keeps the roll before Mandy draws.
  await page.getByRole('button', { name: 'Keep roll' }).click();
  await page.getByRole('button', { name: 'Draw encounter' }).click();
}

test('the player sees the options of a choice and the result of declining it', async ({ page }) => {
  await page.goto('/');
  await playTurnUntilMandyChoice(page, 2);

  const choice = page.getByRole('region', { name: 'Choice' });
  await expect(page.getByRole('heading', { name: 'Turn 2 - Arkham Encounters' })).toBeVisible();
  await expect(choice.getByText('Mandy Thompson decides')).toBeVisible();
  await expect(choice.getByText(/You owe \$4 in late fees/)).toBeVisible();
  await expect(choice.getByText('Accepting costs $4')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Accept' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Decline' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Draw encounter' })).toHaveCount(0);

  await page.getByRole('button', { name: 'Decline' }).click();
  await expect(page.getByRole('region', { name: 'Choice' })).toHaveCount(0);
  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  await expect(mandy.getByText(/Miskatonic U\. streets/i)).toBeVisible();
});

test('the player sees the result of accepting a choice: the cost is paid and they stay', async ({
  page,
}) => {
  await page.goto('/');
  await playTurnUntilMandyChoice(page, 2);

  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  await expect(mandy.getByText('Money: $6')).toBeVisible();

  await page.getByRole('button', { name: 'Accept' }).click();
  await expect(page.getByRole('region', { name: 'Choice' })).toHaveCount(0);
  await expect(mandy.getByText('Money: $2')).toBeVisible();
  await expect(mandy.getByText('Location: Library')).toBeVisible();
});
