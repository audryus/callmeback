// File-based routes, SvelteKit style, on React Router:
//
//   src/routes/+page.tsx            → /
//   src/routes/signin/+page.tsx     → /signin
//   src/routes/app/+layout.tsx      → wraps every page under /app (<Outlet />)
//   src/routes/e/[id]/+page.tsx     → /e/:id
//
// Every route also answers under a language prefix (/pt-BR/app, /de/app):
// the prefix is the router's basename, so routes and <Link>s never carry it.
//
// A +page.tsx or +layout.tsx default-exports its component and may export
// `load`, a React Router loader: it runs before the page renders, and the
// component reads its result with useLoaderData(). Pages are loaded lazily,
// one chunk each.
import { createBrowserRouter, type LoaderFunction, type RouteObject } from 'react-router'
import type { ComponentType } from 'react'
import { basename } from './i18n'
import { ErrorPage } from '../components/ErrorPage'

type RouteModule = { default: ComponentType; load?: LoaderFunction }
type Importer = () => Promise<RouteModule>

const files = import.meta.glob<RouteModule>('../routes/**/+{page,layout}.tsx')

type Node = { page?: Importer; layout?: Importer; children: Map<string, Node> }

// segment turns a folder name into a path segment: [id] → :id.
function segment(name: string): string {
  return name.replace(/^\[(.+)\]$/, ':$1')
}

function lazy(importer: Importer): RouteObject['lazy'] {
  return async () => {
    const m = await importer()
    return { Component: m.default, loader: m.load }
  }
}

// toRoutes turns the folder tree under node into React Router routes.
function toRoutes(node: Node): RouteObject[] {
  const routes: RouteObject[] = []
  if (node.page) routes.push({ index: true, lazy: lazy(node.page) })
  for (const [name, child] of node.children) {
    const children = toRoutes(child)
    routes.push(
      child.layout
        ? { path: segment(name), lazy: lazy(child.layout), children }
        : { path: segment(name), children },
    )
  }
  return routes
}

function buildTree(): Node {
  const root: Node = { children: new Map() }
  for (const [file, importer] of Object.entries(files)) {
    const parts = file.replace('../routes/', '').split('/')
    const kind = parts.pop() === '+layout.tsx' ? 'layout' : 'page'
    let node = root
    for (const part of parts) {
      if (!node.children.has(part)) node.children.set(part, { children: new Map() })
      node = node.children.get(part)!
    }
    node[kind] = importer as Importer
  }
  return root
}

const tree = buildTree()

export const router = createBrowserRouter(
  [
    // Unknown paths and failed pages show ErrorPage (404 or 500 texts).
    tree.layout
      ? { path: '/', lazy: lazy(tree.layout), children: toRoutes(tree), errorElement: <ErrorPage /> }
      : { path: '/', children: toRoutes(tree), errorElement: <ErrorPage /> },
  ],
  { basename: basename() },
)
