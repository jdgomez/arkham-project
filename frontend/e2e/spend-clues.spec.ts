import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test, expect, contentDir } from './fixtures';

// The demo seed never fails a check Mandy can make while she has clues, so this
// test serves a copy of the content where the Library entry the demo draws asks
// for Lore (-1): with Lore 1 no dice are rolled and the check fails.
function contentWithALoreCheckAtTheLibrary(): string {
  const dir = mkdtempSync(join(tmpdir(), 'arkham-content-'));
  cpSync(contentDir, dir, { recursive: true });
  const file = join(dir, 'encounters.yaml');
  const original = readFileSync(file, 'utf8');
  const entry = `        A book in a dark corner of the library whispers terrible things to you.
        You lose 1 Sanity.
      effects:
        - {type: lose, stat: sanity, amount: 1}`;
  const check = `        A book in a dark corner of the library whispers terrible things to you.
        Make a Lore (-1) check or lose 1 Sanity.
      effects:
        - type: check
          skill: lore
          modifier: -1
          required: 1
          on_success:
            - {type: gain, stat: money, amount: 2}
          on_failure:
            - {type: lose, stat: sanity, amount: 1}`;
  if (!original.includes(entry)) throw new Error('the Library entry of the demo card changed');
  writeFileSync(file, original.replace(entry, check));
  return dir;
}

const contentCopy = contentWithALoreCheckAtTheLibrary();

test.use({ contentOverride: contentCopy });

test.afterAll(() => {
  rmSync(contentCopy, { recursive: true, force: true });
});

test('the player spends a clue after a failed roll and sees the extra die and the new outcome', async ({
  page,
}) => {
  await page.goto('/');
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'End movement' }).click();
  await page.getByRole('button', { name: 'Draw encounter' }).click();

  const mandy = page.getByRole('region', { name: 'Mandy Thompson', exact: true });
  const check = page.getByRole('region', { name: 'Last skill check' });
  await expect(check.getByText('Mandy Thompson: Lore check')).toBeVisible();
  await expect(check.getByText('Dice: none')).toBeVisible();
  await expect(check.getByText('Failed')).toBeVisible();
  await expect(mandy.getByText('Clues: 4')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Stop spending clues' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Draw encounter' })).toHaveCount(0);

  await page.getByRole('button', { name: 'Spend clue' }).click();
  await expect(check.getByText('Dice: 5')).toBeVisible();
  await expect(check.getByText('Successes: 1')).toBeVisible();
  await expect(check.getByText('Passed')).toBeVisible();
  await expect(mandy.getByText('Clues: 3')).toBeVisible();
  await expect(mandy.getByText('Money: $8')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Spend clue' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Draw encounter' })).toBeVisible();
});
