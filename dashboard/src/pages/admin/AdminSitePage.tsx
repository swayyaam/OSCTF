import { useState, type ChangeEvent, type SyntheticEvent } from "react";
import { useUpdateSite } from "../../api/admin-hooks";
import { useSite } from "../../api/hooks";
import { RequestError } from "../../api/client";
import type { components } from "../../api/schema";
import { LOGO_TYPES, readLogo } from "../../lib/site";
import { useToast } from "../../components/ui/toast";
import { AdminNav } from "./AdminNav";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { Card, FieldError, Label, Skeleton } from "../../components/ui/misc";

type Site = components["schemas"]["Site"];

const areaClass = "w-full rounded-md border border-border bg-surface p-3 font-mono text-sm text-text";

export function AdminSitePage() {
  const { data: site, isLoading } = useSite();
  return (
    <div>
      <AdminNav />
      <h1 className="mb-4 text-2xl font-bold text-text">Site settings</h1>
      {site ? (
        <SiteForm site={site} />
      ) : isLoading ? (
        <Skeleton className="h-64 w-full" />
      ) : (
        <p className="text-sm text-danger">Site settings could not be loaded. Reload the page to try again.</p>
      )}
    </div>
  );
}

function SiteForm({ site }: { site: Site }) {
  const update = useUpdateSite();
  const { toast } = useToast();
  // Only edited fields are held and sent, so saving a new color never pins the sign-up settings
  // that are still coming from the server's environment.
  const [edits, setEdits] = useState<Partial<Site>>({});
  const [logoError, setLogoError] = useState<string | null>(null);
  const [err, setErr] = useState<RequestError | null>(null);

  const form = { ...site, ...edits };
  const set = (patch: Partial<Site>) => { setEdits((e) => ({ ...e, ...patch })); };
  const fields = err?.api.fields;
  const dirty = Object.keys(edits).length > 0;

  const onLogo = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = ""; // choosing the same file again must fire another change
    if (!file) return;
    setLogoError(null);
    readLogo(file).then(
      (logo) => { set({ logo }); },
      (reason: unknown) => { setLogoError(reason instanceof Error ? reason.message : "That file could not be read."); },
    );
  };

  const onSubmit = (e: SyntheticEvent) => {
    e.preventDefault();
    setErr(null);
    update.mutate(edits, {
      onSuccess: () => {
        setEdits({});
        toast({ title: "Site updated", variant: "success" });
      },
      onError: (e) => { setErr(e as RequestError); },
    });
  };

  return (
    <form onSubmit={onSubmit} className="max-w-xl space-y-4">
      <Card className="space-y-4">
        <h2 className="font-semibold text-text">Branding</h2>
        <div>
          <Label htmlFor="site-name">Site name</Label>
          <Input
            id="site-name"
            value={form.name}
            maxLength={60}
            placeholder="Uses the event name"
            onChange={(e) => { set({ name: e.target.value }); }}
          />
          <FieldError messages={fields?.name} />
        </div>
        <div>
          <Label htmlFor="site-logo">Logo</Label>
          <div className="flex items-center gap-3">
            {form.logo && <img src={form.logo} alt="Current logo" className="h-10 max-w-40 object-contain" />}
            <input
              id="site-logo"
              type="file"
              accept={LOGO_TYPES.join(",")}
              onChange={onLogo}
              className="min-w-0 text-sm text-text-muted file:mr-3 file:cursor-pointer file:rounded-md file:border-0 file:bg-surface-2 file:px-3 file:py-1.5 file:text-sm file:text-text"
            />
            {form.logo && (
              <Button type="button" size="sm" variant="ghost" onClick={() => { set({ logo: "" }); }}>
                Remove
              </Button>
            )}
          </div>
          <p className="mt-1 text-xs text-text-muted">PNG, JPEG, WebP, or SVG, up to 128 KB.</p>
          <FieldError messages={logoError ? [logoError] : fields?.logo} />
        </div>
        <div>
          <Label htmlFor="site-accent">Accent color</Label>
          <div className="flex items-center gap-3">
            <input
              id="site-accent"
              type="color"
              value={form.accent_color || "#6366f1"}
              onChange={(e) => { set({ accent_color: e.target.value }); }}
              className="h-10 w-16 cursor-pointer rounded-md border border-border bg-surface p-1"
            />
            <span className="font-mono text-sm text-text-muted">{form.accent_color || "Default"}</span>
            {form.accent_color && (
              <Button type="button" size="sm" variant="ghost" onClick={() => { set({ accent_color: "" }); }}>
                Use default
              </Button>
            )}
          </div>
          <FieldError messages={fields?.accent_color} />
        </div>
        <div>
          <Label htmlFor="site-theme">Default theme</Label>
          <select
            id="site-theme"
            value={form.default_theme}
            onChange={(e) => { set({ default_theme: e.target.value as Site["default_theme"] }); }}
            className="h-10 w-full rounded-md border border-border bg-surface px-3 text-sm text-text"
          >
            <option value="system">Match the visitor's device</option>
            <option value="light">Light</option>
            <option value="dark">Dark</option>
          </select>
          <p className="mt-1 text-xs text-text-muted">Visitors can still switch themes themselves.</p>
        </div>
      </Card>

      <Card className="space-y-4">
        <h2 className="font-semibold text-text">Content</h2>
        <div>
          <Label htmlFor="site-home">Home page content (markdown)</Label>
          <textarea
            id="site-home"
            rows={8}
            value={form.home_content}
            placeholder="Rules, prizes, sponsors, contact details"
            onChange={(e) => { set({ home_content: e.target.value }); }}
            className={areaClass}
          />
          <FieldError messages={fields?.home_content} />
        </div>
        <div>
          <Label htmlFor="site-footer">Footer text</Label>
          <Input
            id="site-footer"
            value={form.footer_text}
            maxLength={500}
            onChange={(e) => { set({ footer_text: e.target.value }); }}
          />
          <FieldError messages={fields?.footer_text} />
        </div>
      </Card>

      <Card className="space-y-4">
        <h2 className="font-semibold text-text">Sign-up and teams</h2>
        <label className="flex items-center gap-2 text-sm text-text">
          <input
            type="checkbox"
            checked={form.registration_open}
            onChange={(e) => { set({ registration_open: e.target.checked }); }}
          />
          Let visitors create an account
        </label>
        <div>
          <Label htmlFor="site-team-size">Maximum team size</Label>
          <Input
            id="site-team-size"
            type="number"
            min={1}
            max={100}
            required
            value={Number.isNaN(form.team_max_size) ? "" : form.team_max_size}
            onChange={(e) => { set({ team_max_size: e.target.valueAsNumber }); }}
          />
          <p className="mt-1 text-xs text-text-muted">Teams that are already larger keep their members.</p>
          <FieldError messages={fields?.team_max_size} />
        </div>
      </Card>

      {err && !fields && <p className="text-sm text-danger">{err.api.detail ?? err.api.title}</p>}
      <Button type="submit" disabled={!dirty || update.isPending}>
        {update.isPending ? "Saving…" : "Save"}
      </Button>
    </form>
  );
}
