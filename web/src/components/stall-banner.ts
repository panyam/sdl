/**
 * The notice a page shows while its simulation worker isn't answering (#226),
 * with a button that replaces the worker. The root carries no display class,
 * so its `hidden` attribute hides it in pages without Tailwind's preflight too.
 */
export class StallBanner {
    readonly el: HTMLElement;
    private button: HTMLButtonElement;

    constructor(private readonly onRestart: () => Promise<void>) {
        this.el = document.createElement('div');
        this.el.className = 'stall-banner border-b border-amber-300 dark:border-amber-700 bg-amber-50 dark:bg-amber-950 text-amber-900 dark:text-amber-100 text-sm';
        this.el.setAttribute('role', 'alert');
        this.el.hidden = true;

        const row = document.createElement('div');
        row.className = 'flex flex-wrap items-center gap-3 px-4 py-2';
        const text = document.createElement('span');
        text.className = 'flex-1';
        text.textContent = "The simulation isn't responding. This load is more than one browser thread can run.";
        this.button = document.createElement('button');
        this.button.type = 'button';
        this.button.dataset.action = 'restart-stalled';
        this.button.className = 'px-3 py-1 rounded border border-amber-400 dark:border-amber-600 bg-white dark:bg-amber-900 hover:bg-amber-100 dark:hover:bg-amber-800 disabled:opacity-60';
        this.button.textContent = 'Restart with generators stopped';
        this.button.addEventListener('click', () => void this.restart());
        row.append(text, this.button);
        this.el.append(row);
    }

    show(stalled: boolean): void {
        this.el.hidden = !stalled;
    }

    private async restart(): Promise<void> {
        this.button.disabled = true;
        this.button.textContent = 'Restarting…';
        try {
            await this.onRestart();
        } finally {
            this.button.disabled = false;
            this.button.textContent = 'Restart with generators stopped';
        }
    }
}
