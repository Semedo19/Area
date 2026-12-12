import { safeReturnUrl } from './return-url';

describe('safeReturnUrl', () => {
  it('keeps a path of the application', () => {
    expect(safeReturnUrl('/workflows?page=2')).toBe('/workflows?page=2');
  });

  it('refuses addresses that leave the application', () => {
    for (const value of [
      'https://evil.example',
      '//evil.example',
      '/\\evil.example',
      'workflows',
    ]) {
      expect(safeReturnUrl(value), value).toBe('/');
    }
  });

  it('does not send the user back to the login page', () => {
    expect(safeReturnUrl('/login?returnUrl=%2Fworkflows')).toBe('/');
  });

  it('defaults to home without a value', () => {
    expect(safeReturnUrl(null)).toBe('/');
  });
});
