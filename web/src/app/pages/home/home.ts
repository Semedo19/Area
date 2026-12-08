import { Component } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';

@Component({
  selector: 'app-home',
  imports: [TranslocoPipe],
  template: `
    <h1>{{ 'home.title' | transloco }}</h1>
    <p>{{ 'home.intro' | transloco }}</p>
  `,
})
export class Home {}
