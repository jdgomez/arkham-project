import { test, expect } from './fixtures';

// With the demo seed Mandy draws miskatonic-u-3 on turn 4: at the Library she
// owes $4 and may pay it or go to the street; we check the options and the
// result of declining.
test('the player sees the choice options and the result of declining', async ({ page }) => {
  await page.goto('/');
  const accept = page.getByRole('button', { name: 'Accept' });
  const advance = ['Done', 'End movement', 'Encounter', 'Keep roll', 'End phase'];
  // Play on, always taking the first advancing button, until the choice shows up.
  for (let step = 0; step < 100 && !(await accept.isVisible()); step++) {
    for (const name of advance) {
      const button = page.getByRole('button', { name, exact: true });
      if ((await button.count()) > 0 && (await button.first().isEnabled())) {
        await Promise.all([
          page.waitForResponse((r) => r.request().method() === 'POST'),
          button.first().click(),
        ]);
        break;
      }
    }
  }

  const events = page.getByRole('list', { name: 'Recent events' });
  await expect(events.getByText(/^Mandy Thompson draws miskatonic-u-3: You owe \$4/)).toBeVisible();
  await expect(accept).toBeVisible();
  await expect(page.getByRole('button', { name: 'Decline' })).toBeVisible();

  await page.getByRole('button', { name: 'Decline' }).click();

  await expect(page.getByRole('button', { name: 'Decline' })).toHaveCount(0);
  // Declining sends Mandy to the Miskatonic U. Streets.
  await expect(
    page
      .getByRole('region', { name: 'Mandy Thompson - investigator' })
      .getByText('Location: Miskatonic U. Streets'),
  ).toBeVisible();
});
