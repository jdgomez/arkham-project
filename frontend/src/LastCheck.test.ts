import { cleanup, render, screen } from '@testing-library/svelte';
import { afterEach, expect, test } from 'vitest';
import LastCheck from './LastCheck.svelte';
import type { CheckRecord } from './generated/engine';

afterEach(cleanup);

const passed = {
  investigator: 'michael-mcglen',
  skill: 'will',
  dice: '5 5 2 6 2'.split(' ').map(Number),
  successes: 3,
  passed: true,
} as CheckRecord;

test('shows the dice, the successes and a pass', () => {
  render(LastCheck, { check: passed, investigatorName: 'Michael McGlen' });

  expect(screen.getByText('Michael McGlen: Will check')).toBeTruthy();
  expect(screen.getByText('Dice: 5 5 2 6 2')).toBeTruthy();
  expect(screen.getByText('Successes: 3')).toBeTruthy();
  expect(screen.getByText('Passed')).toBeTruthy();
});

test('shows a failed check with no dice', () => {
  render(LastCheck, {
    check: { ...passed, dice: [], successes: 0, passed: false },
    investigatorName: 'Michael McGlen',
  });

  expect(screen.getByText('Dice: none')).toBeTruthy();
  expect(screen.getByText('Failed')).toBeTruthy();
});
