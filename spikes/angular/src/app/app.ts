import { Component, inject, signal } from '@angular/core';
import { HttpClient, HttpErrorResponse } from '@angular/common/http';

type PingResponse = {
  status: string;
};

@Component({
  selector: 'app-root',
  styleUrl: './app.css',
  templateUrl: './app.html',
})
export class App {
  private readonly http = inject(HttpClient);

  protected readonly status = signal<string | null>(null);
  protected readonly error = signal<string | null>(null);

  constructor() {
    this.http.get<PingResponse>('/ping').subscribe({
      next: (data) => this.status.set(data.status),
      error: (err: HttpErrorResponse) => this.error.set(err.message),
    });
  }
}
