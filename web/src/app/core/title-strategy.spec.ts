import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { provideRouter, Router, TitleStrategy } from '@angular/router';
import { translocoTesting } from '../testing';
import { LanguageService } from './language';
import { TranslatedTitleStrategy } from './title-strategy';

@Component({ template: '' })
class Blank {}

describe('TranslatedTitleStrategy', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      imports: [translocoTesting],
      providers: [
        provideRouter([
          { path: '', title: 'title.home', component: Blank },
          { path: 'login', title: 'title.login', component: Blank },
        ]),
        { provide: TitleStrategy, useClass: TranslatedTitleStrategy },
      ],
    });
  });

  it('names each page and follows the language', async () => {
    await TestBed.inject(Router).navigateByUrl('/login');
    const title = TestBed.inject(Title);
    expect(title.getTitle()).toBe('Connexion · AREA');
    TestBed.inject(LanguageService).use('en');
    expect(title.getTitle()).toBe('Log in · AREA');
  });
});
