import { Component } from '@angular/core';
import { TranslocoPipe } from '@jsverse/transloco';

@Component({
  selector: 'app-login',
  imports: [TranslocoPipe],
  template: `<h1>{{ 'login.title' | transloco }}</h1>`,
})
export class Login {}
