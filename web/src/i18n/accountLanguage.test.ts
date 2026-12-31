import { describe, expect, it } from 'vitest';
import i18n from './config';
import { getAccountLanguage } from './accountLanguage';

describe('getAccountLanguage', () => {
  it.each([
    ['es', 'es'],
    ['es-MX', 'es'],
    ['en', 'en'],
    ['en-US', 'en'],
    ['pt-BR', 'es'],
    ['fr', 'es'],
  ])('maps the interface language %s to %s', async (language, expected) => {
    await i18n.changeLanguage(language);
    expect(getAccountLanguage()).toBe(expected);
  });
});
