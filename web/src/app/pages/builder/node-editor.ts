import { DOCUMENT } from '@angular/common';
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
                    (blur)="remember(param.id, $event)"
                  ></textarea>
                } @else {
                  <input
                    matInput
                    [id]="node().controls.id.value + '-' + param.id"
                    [formControlName]="param.id"
                    [required]="param.required"
                    (blur)="remember(param.id, $event)"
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
          <!-- Visible to everyone: where a click on "Insérer" puts the data. -->
          <p class="target" [id]="node().controls.id.value + '-target'">
            @if (target(); as field) {
              {{ 'builder.insertTarget' | transloco: { field: field.name } }}
            } @else {
              {{ 'builder.insertFirst' | transloco }}
            }
          </p>
          <ul>
            @for (key of keys(); track key.path) {
              <li>
                @if (insertable(key)) {
                  <button
                    mat-button
                    type="button"
                    [id]="node().controls.id.value + '-insert-' + key.node + '-' + key.key"
                    [attr.aria-describedby]="node().controls.id.value + '-target'"
                    (click)="insert(key)"
                  >
                    {{ 'builder.insert' | transloco }} <code>{{ key.path }}</code>
                  </button>
                } @else {
                  <code>{{ key.path }}</code>
                }
                — {{ catalogue.name(key.nodeType) }} · {{ keyName(key) }}
              </li>
            }
          </ul>
        </details>
      }

      @if (movable() || removable()) {
        <div class="actions">
          @if (movable()) {
            <!-- Keyboard reordering; the mouse can also drag the node by its handle. -->
            <button
              mat-button
              type="button"
              [id]="node().controls.id.value + '-up'"
              [disabled]="!canMoveUp()"
              (click)="moveUp.emit()"
            >
              {{ 'builder.moveUp' | transloco: { node: label() } }}
            </button>
            <button
              mat-button
              type="button"
              [id]="node().controls.id.value + '-down'"
              [disabled]="!canMoveDown()"
              (click)="moveDown.emit()"
            >
              {{ 'builder.moveDown' | transloco: { node: label() } }}
            </button>
          }
          @if (removable()) {
            <button mat-button type="button" (click)="remove.emit()">
              {{ 'builder.remove' | transloco: { node: label() } }}
            </button>
          }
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
      flex-wrap: wrap;
      justify-content: flex-end;
      gap: 0.5rem;
    }
    .target {
      margin: 0.25rem 0 0;
      font-weight: 500;
    }
    .keys li {
      margin: 0.125rem 0;
    }
  `,
})
export class NodeEditor implements OnInit {
  protected readonly catalogue = inject(Catalogue);
  private readonly document = inject(DOCUMENT);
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
  /** Whether the node can be moved in its list, and to which side. */
  readonly movable = input(false);
  readonly canMoveUp = input(false);
  readonly canMoveDown = input(false);
  readonly moveUp = output<void>();
  readonly moveDown = output<void>();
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

  /** The last text field the user left, and where the caret was in it. */
  private readonly last = signal<{ id: string; start: number; end: number } | null>(null);

  /**
   * The field a key path goes into: the last one used, never a guess. The first parameter is
   * often an identifier (a channel, a repository), where a title has nothing to do.
   */
  protected readonly target = computed(() => {
    const last = this.last();
    const param = (this.spec()?.params ?? []).find(
      (field) => field.id === last?.id && field.type !== 'boolean',
    );
    return param ? { id: param.id, name: this.catalogue.text(param.name), type: param.type } : null;
  });

  /** A number parameter takes a lone key path of type number (contract): only those fit. */
  protected insertable(key: VisibleKey): boolean {
    const target = this.target();
    return target !== null && (target.type !== 'number' || key.type === 'number');
  }

  protected remember(id: string, event: Event): void {
    const field = event.target as HTMLInputElement | HTMLTextAreaElement;
    const end = field.value.length;
    this.last.set({ id, start: field.selectionStart ?? end, end: field.selectionEnd ?? end });
  }

  /**
   * Puts the key path where the caret was, replacing a selection, then gives the field back the
   * focus with the caret after the key path: the keyboard user goes on typing (#93).
   */
  protected insert(key: VisibleKey): void {
    const target = this.target();
    if (!target) {
      return;
    }
    const control = this.node().controls.params.controls[target.id];
    const value = String(control.value);
    const last = this.last();
    // A number takes the key path alone: it replaces the whole value.
    const [start, end] =
      target.type === 'number'
        ? [0, value.length]
        : last?.id === target.id
          ? [last.start, last.end]
          : [value.length, value.length];
    control.setValue(value.slice(0, start) + key.path + value.slice(end));
    control.markAsDirty();
    const caret = start + key.path.length;
    this.last.set({ id: target.id, start: caret, end: caret });
    const field = this.document.getElementById(`${this.node().controls.id.value}-${target.id}`);
    if (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) {
      field.focus();
      field.setSelectionRange(caret, caret);
    }
  }

  protected param$(id: string): AbstractControl {
    return this.node().controls.params.controls[id];
  }

  protected keyName(key: VisibleKey): string {
    const output = this.catalogue.nodeType(key.nodeType)?.outputs.find((o) => o.id === key.key);
    return output ? this.catalogue.text(output.name) : key.key;
  }
}
