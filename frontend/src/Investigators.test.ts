import { cleanup, render, screen, within } from '@testing-library/svelte';
import { afterEach, expect, test } from 'vitest';
import Investigators from './Investigators.svelte';
import type { Area } from './generated/content';
import type { InvestigatorView } from './generated/engine';

afterEach(cleanup);

const board = [
  { id: 'library', name: 'Library', connections: [] },
  { id: 'river-docks', name: 'River Docks', connections: [] },
] as Area[];

const mandy: InvestigatorView = {
  id: 'mandy-thompson',
  name: 'Mandy Thompson',
  location: 'library',
  sanity: 5,
  maxSanity: 5,
  stamina: 5,
  maxStamina: 5,
  focus: 2,
  focusLeft: 2,
  movesLeft: 0,
  skills: { speed: 3, sneak: 1, fight: 2, will: 4, lore: 3, luck: 1 },
  money: 6,
  clues: 4,
};
const michael: InvestigatorView = {
  ...mandy,
  id: 'michael-mcglen',
  name: 'Michael McGlen',
  location: 'river-docks',
  sanity: 3,
  maxSanity: 3,
  stamina: 7,
  maxStamina: 7,
  focus: 1,
  focusLeft: 1,
  movesLeft: 0,
  money: 8,
  clues: 0,
};

test('lists each investigator with location, stats, skills, money and clues', () => {
  render(Investigators, { investigators: [mandy, michael], board, firstPlayer: mandy.id });

  const card = screen.getByRole('region', { name: 'Mandy Thompson' });
  expect(within(card).getByText('Location: Library')).toBeTruthy();
  expect(within(card).getByText('Sanity: 5/5')).toBeTruthy();
  expect(within(card).getByText('Stamina: 5/5')).toBeTruthy();
  expect(within(card).getByText('Focus: 2')).toBeTruthy();
  expect(within(card).getByText('Speed 3, Sneak 1, Fight 2, Will 4, Lore 3, Luck 1')).toBeTruthy();
  expect(within(card).getByText('Money: $6')).toBeTruthy();
  expect(within(card).getByText('Clues: 4')).toBeTruthy();

  const other = screen.getByRole('region', { name: 'Michael McGlen' });
  expect(within(other).getByText('Location: River Docks')).toBeTruthy();
  expect(within(other).getByText('Stamina: 7/7')).toBeTruthy();
});

test('marks only the first player', () => {
  render(Investigators, { investigators: [mandy, michael], board, firstPlayer: mandy.id });

  expect(screen.getByText('First player: Mandy Thompson')).toBeTruthy();
  expect(
    within(screen.getByRole('region', { name: 'Mandy Thompson' })).getByText('First player'),
  ).toBeTruthy();
  expect(
    within(screen.getByRole('region', { name: 'Michael McGlen' })).queryByText('First player'),
  ).toBeNull();
});
