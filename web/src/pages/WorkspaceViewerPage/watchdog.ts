/**
 * Notices when the simulation's worker stops answering (#226).
 *
 * Wasm runs Go on one thread. A load that keeps that thread busy starves every
 * request the page sends, Stop included, so the page has to notice by itself.
 * While started, the watchdog pings once a second and keeps one ping in flight.
 * A ping with no reply after `timeout` ms counts as a stall, and its late reply
 * clears it. A failed ping counts as an answer: the worker was free to reply.
 */
export class Watchdog {
    private timer: ReturnType<typeof setInterval> | null = null;
    private inFlight = false;
    private isStalled = false;
    // Bumped by stop(), so replies to pings sent before it are ignored.
    private generation = 0;

    constructor(
        private readonly ping: () => Promise<unknown>,
        private readonly onChange: (stalled: boolean) => void,
        private readonly interval = 1000,
        private readonly timeout = 3000,
    ) {}

    get stalled(): boolean {
        return this.isStalled;
    }

    /** Starts pinging. Calling it again while started does nothing. */
    start(): void {
        if (this.timer) return;
        this.timer = setInterval(() => this.tick(), this.interval);
    }

    /** Stops pinging and clears a stall, telling onChange if there was one. */
    stop(): void {
        if (this.timer) clearInterval(this.timer);
        this.timer = null;
        this.generation++;
        this.inFlight = false;
        this.set(false);
    }

    private tick(): void {
        if (this.inFlight) return;
        this.inFlight = true;
        const gen = this.generation;
        const timeout = setTimeout(() => {
            if (gen === this.generation && this.inFlight) this.set(true);
        }, this.timeout);
        const answered = () => {
            clearTimeout(timeout);
            if (gen !== this.generation) return;
            this.inFlight = false;
            this.set(false);
        };
        this.ping().then(answered, answered);
    }

    private set(stalled: boolean): void {
        if (stalled === this.isStalled) return;
        this.isStalled = stalled;
        this.onChange(stalled);
    }
}
