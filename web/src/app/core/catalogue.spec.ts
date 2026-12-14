import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { About } from '@api';
import { translocoTesting } from '../testing';
import { Catalogue } from './catalogue';

describe('Catalogue', () => {
  it('names a service by its id when it has neither the active language nor English', async () => {
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    const catalogue = TestBed.inject(Catalogue);
    const loaded = catalogue.load();
    TestBed.inject(HttpTestingController)
      .expectOne('/api/about.json')
      .flush({
        schema_version: '1.0',
        languages: ['fr', 'en'],
        services: [
          {
            id: 'github',
            name: { de: 'GitHub' },
            description: {},
            subscription: 'oauth2',
            actions: [],
            reactions: [],
          },
        ],
        condition_operators: {},
      } as unknown as About);
    expect(await loaded).toBe(true);
    expect(catalogue.name('github')).toBe('github');
  });
});
