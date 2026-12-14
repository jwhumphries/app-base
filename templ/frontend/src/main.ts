// Must stay first: installs React Fast Refresh for server-rendered pages in
// dev; empty in builds.
import '@vitejs/plugin-react/preamble';
import htmx from 'htmx.org';
import {initDialogs} from './dialogs';
import {configureHtmx} from './htmx';
import {defineIslands} from './islands/element';
import {islands} from './islands/registry';
import {initToasts} from './toast';

window.htmx = htmx;
configureHtmx(htmx, document);
initToasts(document);
initDialogs(document);
defineIslands(islands);
