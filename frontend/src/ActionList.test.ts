import { cleanup, render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, expect, test, vi } from 'vitest';
import ActionList from './ActionList.svelte';

afterEach(cleanup);

test('renders one button per Available Action', () => {
  render(ActionList, { actions: [{ type: 'End phase' }, { type: 'Dance' }], onaction: vi.fn() });

  expect(screen.getAllByRole('button').map((button) => button.textContent)).toEqual([
    'End phase',
    'Dance',
  ]);
});

test('clicking an Action emits it', async () => {
  const onaction = vi.fn();
  render(ActionList, { actions: [{ type: 'End phase' }], onaction });

  await userEvent.click(screen.getByRole('button', { name: 'End phase' }));

  expect(onaction).toHaveBeenCalledExactlyOnceWith({ type: 'End phase' });
});

test('while disabled, the Actions cannot be clicked', async () => {
  const onaction = vi.fn();
  render(ActionList, { actions: [{ type: 'End phase' }], onaction, disabled: true });

  const button = screen.getByRole('button', { name: 'End phase' });
  await userEvent.click(button);

  expect(button.hasAttribute('disabled')).toBe(true);
  expect(onaction).not.toHaveBeenCalled();
});

test('a slider Action is labeled with the pair and the direction', () => {
  render(ActionList, {
    actions: [{ type: 'Move slider', slider: 'fightWill', direction: 'right' }],
    onaction: vi.fn(),
  });

  expect(screen.getByRole('button', { name: 'Move Fight/Will right' })).toBeTruthy();
});

test('labels a move with the name of the area it goes to', () => {
  const board = [{ id: 'library', name: 'Library', connections: [] }];
  render(ActionList, { actions: [{ type: 'Move', to: 'library' }], board, onaction: vi.fn() });

  expect(screen.getByRole('button', { name: 'Move to Library' })).toBeTruthy();
});
