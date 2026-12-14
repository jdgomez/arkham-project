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

test('tells the slider Actions apart by slider and direction and sends the whole Action', async () => {
  const onaction = vi.fn();
  const shift = { type: 'Shift slider', slider: 'speed-sneak', direction: 'right' } as const;
  render(ActionList, {
    actions: [shift, { ...shift, slider: 'fight-will', direction: 'left' }, { type: 'Done' }],
    onaction,
  });

  await userEvent.click(screen.getByRole('button', { name: 'Shift Speed/Sneak right' }));

  expect(screen.getByRole('button', { name: 'Shift Fight/Will left' })).toBeDefined();
  expect(screen.getByRole('button', { name: 'Done' })).toBeDefined();
  expect(onaction).toHaveBeenCalledExactlyOnceWith(shift);
});

test('names the area of a Move Action and sends the whole Action', async () => {
  const onaction = vi.fn();
  const moveToStreets = { type: 'Move', to: 'miskatonic-u-streets' } as const;
  render(ActionList, {
    actions: [moveToStreets, { type: 'End movement' }],
    areaNames: { 'miskatonic-u-streets': 'Miskatonic U. Streets' },
    onaction,
  });

  await userEvent.click(screen.getByRole('button', { name: 'Move to Miskatonic U. Streets' }));

  expect(screen.getByRole('button', { name: 'End movement' })).toBeDefined();
  expect(onaction).toHaveBeenCalledExactlyOnceWith(moveToStreets);
});
