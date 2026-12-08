import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { CatalogueService, provideApi } from '@api';
import { authInterceptor } from './auth.interceptor';

describe('generated API client', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
        provideApi('/api'),
      ],
    });
  });

  afterEach(() => TestBed.inject(HttpTestingController).verify());

  it('calls the API under /api with the session cookie', () => {
    let languages: string[] = [];
    TestBed.inject(CatalogueService)
      .getAbout()
      .subscribe((about) => (languages = about.languages));
    const req = TestBed.inject(HttpTestingController).expectOne('/api/about.json');
    expect(req.request.method).toBe('GET');
    expect(req.request.withCredentials).toBe(true);
    req.flush({
      schema_version: '1.0',
      languages: ['fr', 'en'],
      services: [],
      condition_operators: [],
    });
    expect(languages).toEqual(['fr', 'en']);
  });
});
