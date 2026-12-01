"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Boxes, Layers, Network, Receipt, Server, ShoppingCart } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import type {
  MockChargingPolicy,
  MockProduct,
  MockResourceSpec,
  MockServiceSpec,
  MockSliceTemplate,
} from "@/lib/mock/catalog";

interface CatalogData {
  products: MockProduct[];
  services: MockServiceSpec[];
  resources: MockResourceSpec[];
  slices: MockSliceTemplate[];
  charging: MockChargingPolicy[];
}

export default function Page() {
  const { data, isLoading } = useQuery({
    queryKey: ["catalog"],
    queryFn: async () => (await (await fetch("/api/catalog")).json()) as CatalogData,
  });

  return (
    <div className="space-y-6">
      <PageHeader
        title="Catalog Studio"
        subtitle="TMF620 product · TMF633 service · TMF634 resource · slice templates · charging policies."
      />

      <section className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-5">
        <Tile icon={<ShoppingCart className="size-4" />} label="Products" value={data?.products?.length ?? 0} href="/catalog/product" loading={isLoading} />
        <Tile icon={<Boxes className="size-4" />} label="Services" value={data?.services?.length ?? 0} href="/catalog/service" loading={isLoading} />
        <Tile icon={<Server className="size-4" />} label="Resources" value={data?.resources?.length ?? 0} href="/catalog/resource" loading={isLoading} />
        <Tile icon={<Layers className="size-4" />} label="Slice templates" value={data?.slices?.length ?? 0} href="/catalog/slice" loading={isLoading} />
        <Tile icon={<Receipt className="size-4" />} label="Charging policies" value={data?.charging?.length ?? 0} href="/catalog/charging" loading={isLoading} />
      </section>

      <Card>
        <CardHeader>
          <CardTitle>How catalog flows into the network</CardTitle>
        </CardHeader>
        <CardContent className="grid grid-cols-1 gap-3 text-sm text-muted-foreground md:grid-cols-3">
          <CrossRef
            icon={<ShoppingCart className="size-4" />}
            title="Products"
            body="Define what customers buy. Each product references one or more services and exactly one charging policy."
            cite={["TMF620"]}
          />
          <CrossRef
            icon={<Network className="size-4" />}
            title="Services & Resources"
            body="Translate products into network-facing specs (slice, AMBR, DNN, QI) and physical resources (SIM, eSIM, CPE)."
            cite={["TMF633", "TMF634", "TS 23.501"]}
          />
          <CrossRef
            icon={<Receipt className="size-4" />}
            title="Charging policies"
            body="How CHF + mediation rate usage — grant sizes, validity, online/offline mode."
            cite={["TS 32.290", "TS 32.291"]}
          />
        </CardContent>
      </Card>
    </div>
  );
}

function Tile({
  icon,
  label,
  value,
  href,
  loading,
}: {
  icon: React.ReactNode;
  label: string;
  value: number;
  href: string;
  loading: boolean;
}) {
  return (
    <Link href={href}>
      <Card className="transition-colors hover:bg-muted/40">
        <CardContent className="space-y-1 p-4">
          <div className="flex items-center gap-2 text-xs uppercase tracking-wide text-muted-foreground">
            {icon}
            {label}
          </div>
          {loading ? (
            <Skeleton className="h-8 w-16" />
          ) : (
            <div className="kpi-num text-2xl font-semibold tabular-nums">{value}</div>
          )}
        </CardContent>
      </Card>
    </Link>
  );
}

function CrossRef({
  icon,
  title,
  body,
  cite,
}: {
  icon: React.ReactNode;
  title: string;
  body: string;
  cite: string[];
}) {
  return (
    <div className="rounded-md border p-3">
      <div className="flex items-center gap-2 text-foreground">
        {icon}
        <span className="font-medium">{title}</span>
      </div>
      <p className="mt-1 text-xs">{body}</p>
      <div className="mt-2 flex flex-wrap gap-1">
        {cite.map((c) => (
          <span key={c} className="rounded bg-muted px-1.5 py-0.5 font-mono text-[10px]">
            {c}
          </span>
        ))}
      </div>
    </div>
  );
}
