import { DOCUMENT } from '@angular/common';
import { TestBed } from '@angular/core/testing';
import { ExternalNavigation } from './external-navigation';

describe('ExternalNavigation', () => {
  let assign: ReturnType<typeof vi.fn>;
  let navigation: ExternalNavigation;

  beforeEach(() => {
    assign = vi.fn();
    TestBed.configureTestingModule({
      providers: [{ provide: DOCUMENT, useValue: { location: { assign } } }],
    });
    navigation = TestBed.inject(ExternalNavigation);
  });

  it('opens an https address', () => {
    expect(navigation.go('https://github.com/login/oauth/authorize?state=s')).toBe(true);
    expect(assign).toHaveBeenCalledWith('https://github.com/login/oauth/authorize?state=s');
  });

  it.each(['http://github.com/login', 'javascript:alert(1)', 'data:text/html,x', 'not a url', ''])(
    'refuses %j',
    (url) => {
      expect(navigation.go(url)).toBe(false);
      expect(assign).not.toHaveBeenCalled();
    },
  );
});
