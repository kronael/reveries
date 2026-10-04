import * as React from "react";
import {
  BrowserRouter,
} from "react-router-dom";

import Logger from '@home-gallery/logger'

import { LastLocationProvider } from './utils/lastLocation/LastLocationProvider'
import { AppRoutes } from "./AppRoutes";
import { AppContextProvider } from "./AppContext";
import LoadDatabaseAndEvents from "./init/LoadDatabaseAndEvents";


export const Main = () => {
  // The server may send a relative base such as "./" or "../"; the router
  // needs the absolute path it resolves to.
  const base = new URL(document.baseURI).pathname;
  // Browser router should serve base path /pictures/ by url path /pictures
  const basename = base.match(/[^/]\/$/) ? base.substring(0, base.length - 1) : base

  Logger.setLevel('trace')

  return (
    <BrowserRouter basename={basename}>
      <LastLocationProvider>
        <AppContextProvider>
          <LoadDatabaseAndEvents>
            <AppRoutes />
          </LoadDatabaseAndEvents>
        </AppContextProvider>
      </LastLocationProvider>
    </BrowserRouter>
  );
}
