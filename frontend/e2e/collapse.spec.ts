import { test, expect } from './fixtures';

// Playing on with the demo seed, an investigator is eventually taken to 0
// Stamina or Sanity by an encounter; we check the event and the new values.
test('the player sees an investigator knocked unconscious or driven insane', async ({ page }) => {
  await page.goto('/');
  const events = page.getByRole('list', { name: 'Recent events' });
  const collapse = events.getByText(/: (knocked unconscious|driven insane)$/);
  const advance = ['Done', 'End movement', 'Encounter', 'Keep roll', 'Decline', 'End phase'];
  for (let step = 0; step < 400 && (await collapse.count()) === 0; step++) {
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
  await expect(collapse.first()).toBeVisible();
  const text = (await collapse.first().textContent()) ?? '';
  const name = text.split(':')[0];
  const stat = text.includes('unconscious') ? 'Stamina: 1' : 'Sanity: 1';
  await expect(page.getByRole('region', { name: `${name} - investigator` })).toContainText(stat);
});
