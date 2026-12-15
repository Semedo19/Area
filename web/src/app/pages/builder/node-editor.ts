import { Component, computed, inject, input, OnInit, output, signal } from '@angular/core';
import { AbstractControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { AboutNodeType, AboutService } from '@api';
import { TranslocoPipe } from '@jsverse/transloco';
import { Catalogue } from '../../core/catalogue';
import { messages } from '../../core/form-errors';
import { NodeForm, setNodeType, VisibleKey } from './draft';

/** One node of the builder: its type, chosen from the catalogue, then its parameters. */
@Component({
  selector: 'app-node-editor',
  imports: [
    ReactiveFormsModule,
    MatButtonModule,
    MatCheckboxModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    TranslocoPipe,
  ],
  template: `
    <fieldset class="node" [formGroup]="node()">
      <legend>{{ label() }}</legend>

      <mat-form-field appearance="outline" subscriptSizing="dynamic">
        <mat-label>{{ 'builder.type' | transloco }}</mat-label>
        <mat-select
          [id]="node().controls.id.value + '-type'"
          formControlName="type"
          panelClass="area-select-panel"
          [placeholder]="'builder.chooseType' | transloco"
          (selectionChange)="typeChanged()"
        >
          <!-- Closed, the field shows the name only; the open list adds the explanation. -->
          <mat-select-trigger>{{ spec() ? catalogue.text(spec()!.name) : '' }}</mat-select-trigger>
          @for (service of services(); track service.id) {
            <mat-optgroup [label]="catalogue.text(service.name)">
              @for (type of choices(service); track type.id) {
                <mat-option [value]="type.id" [attr.data-value]="type.id">
                  <span class="option-name">{{ catalogue.text(type.name) }}</span>
                  <span class="option-desc">{{ catalogue.text(type.description) }}</span>
                </mat-option>
              }
            </mat-optgroup>
          }
        </mat-select>
        @if (spec(); as type) {
          <mat-hint>{{ catalogue.text(type.description) }}</mat-hint>
        }
        <mat-error>
          @for (m of messages(node().controls.type); track m.key) {
            {{ m.key | transloco: m.params }}
          }
        </mat-error>
      </mat-form-field>

      @if (spec(); as type) {
        <div formGroupName="params" class="params">
          @for (param of type.params; track param.id) {
            @if (param.type === 'boolean') {
              <div class="boolean">
                <mat-checkbox
                  [formControlName]="param.id"
                  [aria-describedby]="node().controls.id.value + '-' + param.id + '-hint'"
                  >{{ catalogue.text(param.name) }}</mat-checkbox
                >
                <p class="hint" [id]="node().controls.id.value + '-' + param.id + '-hint'">
                  {{ catalogue.text(param.description) }}
                </p>
                @if (param$(param.id).touched) {
                  @for (m of messages(param$(param.id)); track m.key) {
                    <p class="field-error" role="alert">{{ m.key | transloco: m.params }}</p>
                  }
                }
              </div>
            } @else {
              <mat-form-field appearance="outline" subscriptSizing="dynamic">
                <mat-label>{{ catalogue.text(param.name) }}</mat-label>
                @if (param.type === 'string_list') {
                  <textarea
                    matInput
                    rows="3"
                    [id]="node().controls.id.value + '-' + param.id"
                    [formControlName]="param.id"
                    [required]="param.required"
                  ></textarea>
                } @else {
                  <input
                    matInput
                    [id]="node().controls.id.value + '-' + param.id"
                    [formControlName]="param.id"
                    [required]="param.required"
                  />
                }
                <mat-hint>
                  {{ catalogue.text(param.description) }}
                  @if (param.type === 'string_list') {
                    {{ 'builder.oneItemPerLine' | transloco }}
                  }
                </mat-hint>
                <mat-error>
                  @for (m of messages(param$(param.id)); track m.key) {
                    {{ m.key | transloco: m.params }}
                  }
                </mat-error>
              </mat-form-field>
            }
          }
        </div>
      }

      @if (keys().length > 0) {
        <details class="keys">
          <summary>{{ 'builder.availableData' | transloco: { count: keys().length } }}</summary>
          <p>{{ 'builder.availableDataHint' | transloco: hintParams }}</p>
          <ul>
            @for (key of keys(); track key.path) {
              <li>
                <code>{{ key.path }}</code>
                — {{ catalogue.name(key.nodeType) }} · {{ keyName(key) }}
              </li>
            }
          </ul>
        </details>
      }

      @if (removable()) {
        <div class="actions">
          <button mat-button type="button" (click)="remove.emit()">
            {{ 'builder.remove' | transloco: { node: label() } }}
          </button>
        </div>
      }
    </fieldset>
  `,
  styles: `
    :host {
      display: block;
      animation: area-rise 450ms var(--area-ease) both;
    }
    .node {
      display: grid;
      gap: 0.5rem;
      margin: 0;
      padding: 1.5rem;
      border: none;
      border-radius: 24px;
      background: var(--area-card);
    }
    legend {
      /* Floated, the legend sits inside the card instead of across its top edge. */
      float: left;
      width: 100%;
      margin: 0 0 0.75rem;
      padding: 0;
      font-size: 1.0625rem;
      font-weight: 600;
      letter-spacing: -0.01em;
      color: var(--area-ink);
    }
    legend + * {
      clear: both;
    }
    .params {
      display: grid;
      gap: 0.5rem;
    }
    .keys,
    .hint,
    .field-error {
      font: var(--mat-sys-body-small);
    }
    .hint {
      margin: 0 0 0 2.5rem;
      color: var(--mat-sys-on-surface-variant);
    }
    .field-error {
      margin: 0 0 0 2.5rem;
      color: var(--mat-sys-error);
    }
    .keys ul {
      margin: 0.25rem 0 0;
      padding-left: 1.25rem;
    }
    .keys code {
      overflow-wrap: anywhere;
    }
    .actions {
      display: flex;
      justify-content: flex-end;
    }
  `,
})
export class NodeEditor implements OnInit {
  protected readonly catalogue = inject(Catalogue);
  protected readonly messages = messages;
  /** Written here, not in the template: braces inside an interpolation would end it. */
  protected readonly hintParams = { example: '{{ trigger.title }}' };

  readonly node = input.required<NodeForm>();
  readonly kind = input.required<'action' | 'reaction'>();
  readonly label = input.required<string>();
  /** The keys this node can read: those of the nodes before it on its path. */
  readonly keys = input<readonly VisibleKey[]>([]);
  readonly removable = input(false);
  readonly remove = output<void>();
  /** Emitted when the type changes, so the page can refresh what later nodes can read. */
  readonly typeChange = output<void>();

  /** The chosen type; a node keeps its editor, so reading it at init and on change suffices. */
  private readonly typeValue = signal('');
  protected readonly spec = computed(() => this.catalogue.nodeType(this.typeValue()));

  ngOnInit(): void {
    this.typeValue.set(this.node().controls.type.value);
  }
  protected readonly services = computed(() =>
    this.catalogue.services().filter((service) => this.choices(service).length > 0),
  );

  protected choices(service: AboutService): readonly AboutNodeType[] {
    const nodes = this.kind() === 'action' ? service.actions : service.reactions;
    // A stored workflow keeps a type that became deprecated (ADR 0012): it stays offered.
    return nodes.filter((node) => !node.deprecated || node.id === this.typeValue());
  }

  protected typeChanged(): void {
    const type = this.node().controls.type.value;
    setNodeType(this.node(), this.catalogue.nodeType(type));
    this.typeValue.set(type);
    this.typeChange.emit();
  }

  protected param$(id: string): AbstractControl {
    return this.node().controls.params.controls[id];
  }

  protected keyName(key: VisibleKey): string {
    const output = this.catalogue.nodeType(key.nodeType)?.outputs.find((o) => o.id === key.key);
    return output ? this.catalogue.text(output.name) : key.key;
  }
}
