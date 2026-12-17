import { cleanup, render, screen } from '@testing-library/svelte';
import { afterEach, expect, test } from 'vitest';
import ChoicePrompt from './ChoicePrompt.svelte';
import type { Choice } from './generated/engine';

afterEach(cleanup);

const choice = {
  investigator: 'mandy-thompson',
  text: 'You owe $4 in late fees. Pay them or go to the street!',
  cost: 4,
  onAccept: [],
  onDecline: [],
} as Choice;

test('shows who decides, the text and the cost', () => {
  render(ChoicePrompt, { choice, investigatorName: 'Mandy Thompson' });

  expect(screen.getByRole('region', { name: 'Choice' })).toBeTruthy();
  expect(screen.getByText('Mandy Thompson decides')).toBeTruthy();
  expect(screen.getByText(choice.text)).toBeTruthy();
  expect(screen.getByText('Accepting costs $4')).toBeTruthy();
});

test('says a free choice costs nothing', () => {
  render(ChoicePrompt, { choice: { ...choice, cost: 0 }, investigatorName: 'Mandy Thompson' });

  expect(screen.getByText('Accepting is free')).toBeTruthy();
});
