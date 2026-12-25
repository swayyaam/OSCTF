import { Button } from "../components/ui/button";

/** ErrorPage replaces a page that crashed. The router logs the error itself to the console. */
export function ErrorPage() {
  return (
    <div role="alert" className="mx-auto max-w-md space-y-4 py-20 text-center">
      <h1 className="text-2xl font-bold text-text">Something went wrong</h1>
      <p className="text-text-muted">
        This page could not be shown. Reload to try again. If it keeps happening, tell the organizers.
      </p>
      <div className="flex justify-center gap-3">
        <Button onClick={() => { window.location.reload(); }}>Reload page</Button>
        {/* A full page load, not a router link: it also recovers when the app shell itself crashed. */}
        <Button variant="secondary" onClick={() => { window.location.assign("/"); }}>
          Go to home page
        </Button>
      </div>
    </div>
  );
}
