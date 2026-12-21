(function () {
  "use strict";

  const svgNamespace = "http://www.w3.org/2000/svg";

  // Round only the bends. The two terminal segments stay radial and
  // straight, even when the channel is very close to the node.
  function roundedRail(points) {
    const first = points[0], last = points[points.length - 1];
    let path = `M ${first.x} ${first.y}`;
    for (let i = 1; i < points.length - 1; i++) {
      const a = points[i - 1], b = points[i], c = points[i + 1];
      const incoming = Math.hypot(a.x - b.x, a.y - b.y);
      const outgoing = Math.hypot(c.x - b.x, c.y - b.y);
      const radius = Math.min(12, incoming / 2, outgoing / 2);
      if (!radius) continue;
      const before = radius / incoming, after = radius / outgoing;
      path += ` L ${b.x + (a.x - b.x) * before} ${b.y + (a.y - b.y) * before}
        Q ${b.x} ${b.y} ${b.x + (c.x - b.x) * after} ${b.y + (c.y - b.y) * after}`;
    }
    return path + ` L ${last.x} ${last.y}`;
  }

  function flowPaths(points, edges, width, gutter, dense, leftInset = 0) {
    const rows = [...points.values()];
    const paths = new Map();
    const links = edges.filter(edge => points.has(edge.prerequisiteID) && points.has(edge.dependentID)).map(edge => {
      const a = points.get(edge.prerequisiteID), b = points.get(edge.dependentID);
      return { edge, a, b, span: Math.abs(a.row - b.row) };
    }).sort((a, b) => a.span - b.span);
    const trunks = new Map();
    const directions = new Map();
    const bends = rows.map(() => []);
    const occupied = rows.map(() => []);
    function direction(a, b) {
      const length = Math.hypot(b.x - a.x, b.y - a.y);
      return { x: (b.x - a.x) / length, y: (b.y - a.y) / length };
    }
    function endpointCost(node, vector) {
      let cost = 0;
      for (const other of directions.get(node) || []) {
        const dot = vector.x * other.x + vector.y * other.y;
        cost += Math.max(0, dot - .86) * 900;
      }
      return cost;
    }
    function remember(node, vector, gap) {
      if (!directions.has(node)) directions.set(node, []);
      directions.get(node).push(vector);
      const radius = node.width / 2 + gap;
      return { x: node.x + radius * vector.x, y: node.y + radius * vector.y };
    }

    // Give short links first choice. Try line of sight before introducing
    // a bend. Compare alternatives at the same row heights as the nodes.
    for (const { edge, a, b, span } of links) {
      const step = Math.sign(b.row - a.row);
      const height = Math.abs(b.y - a.y);
      const direct = Math.hypot(b.x - a.x, height);
      let best = Infinity, route;
      const long = dense && step > 0 && span >= 5 && !edge.proposalState;
      const trunk = long && trunks.get(a);
      const firstGap = Math.min(a.row, a.row + step);
      const lastGap = Math.min(b.row, b.row - step);
      function closeTurn(turn, gap) {
        for (let i = Math.max(0, gap - 1); i <= gap + 1; i++) {
          for (const other of bends[i]) {
            if (Math.abs(other.x - turn.x) < 10 && Math.abs(other.y - turn.y) < 24) return true;
          }
        }
        return false;
      }
      function consider(vertices, shared = false) {
        const start = direction(a, vertices[1]);
        const end = direction(b, vertices[vertices.length - 2]);
        let cost = (shared ? 0 : endpointCost(a, start)) + endpointCost(b, end) + (vertices.length - 2) * 13;
        // The midpoint samples can miss two nearby turns that look
        // like a junction even though their tracks are independent.
        if (dense && vertices.length === 4) {
          if (!shared && closeTurn(vertices[1], firstGap)) cost += 160;
          if (closeTurn(vertices[2], lastGap)) cost += 160;
        }
        if (cost >= best) return;
        let length = 0;
        for (let i = 1; i < vertices.length; i++) {
          const p = vertices[i - 1], q = vertices[i];
          length += Math.hypot(q.x - p.x, q.y - p.y);
        }
        cost += length - direct;
        const samples = [];
        // Only score the extension past the previous branch.
        let segment = shared ? 2 : 1;
        for (let i = shared ? trunk.row - 1 : a.row; i !== b.row; i += step) {
          const next = i + step;
          const row = rows[next];
          const mid = (rows[i].y + row.y) / 2;
          while (step * (mid - vertices[segment].y) > 0) segment++;
          const p = vertices[segment - 1], q = vertices[segment];
          const slope = (q.x - p.x) / (q.y - p.y);
          const x = p.x + (mid - p.y) * slope;
          const slot = Math.min(i, next);
          for (const other of occupied[slot]) {
            if (shared && other === trunk.sample) continue;
            const gap = Math.abs(other.x - x);
            const divergence = Math.abs(other.slope - slope);
            if (gap < 6 && divergence < .25) cost += 85;
            else if (gap < divergence * Math.abs(row.y - mid) - 1) {
              // Shallow crossings look like one line splitting in two.
              const sine = divergence / (Math.hypot(1, slope) * Math.hypot(1, other.slope));
              cost += 20 + 90 * Math.max(0, .7 - sine);
            }
          }
          samples.push({ slot, x, slope });
          if (next !== b.row) {
            while (step * (row.y - vertices[segment].y) > 0) segment++;
            const u = vertices[segment - 1], v = vertices[segment];
            const dx = v.x - u.x, dy = v.y - u.y;
            const clearance = Math.abs((row.x - u.x) * dy - (row.y - u.y) * dx) / Math.hypot(dx, dy);
            if (clearance < row.width / 2 + 6) cost += 1000;
          }
          if (cost >= best) return;
        }
        best = cost;
        route = { vertices, start, end, samples, shared };
      }
      // An inverted dependency can be shown alongside its deleted
      // reverse. Route the upward annotation around the live arrow.
      if (step > 0 && (span === 1 || a.x === b.x)) consider([a, b]);
      if ((span > 1 || step < 0) && best > 0) {
        const inset = Math.min(height * .4, 38);
        if (trunk) {
          consider([a, trunk.first, { x: trunk.first.x, y: b.y - inset }, b], true);
        }
        const spacing = Math.max(8, width / (edges.length > 160 ? 8 : dense ? 40 : 24));
        const margin = Math.min(width / 4, gutter || 7);
        for (let x = leftInset + margin; x <= width - margin; x += spacing) {
          if (step < 0 && span === 1 && Math.abs(x - (a.x + b.x) / 2) < 14) continue;
          const first = { x, y: a.y + step * inset };
          const last = { x, y: b.y - step * inset };
          consider([a, first, last, b]);
          // Separate crowded arrowheads by changing where the straight
          // approach leaves the track, keeping it radial all the way.
          if (directions.has(b) && Math.abs(x - b.x) > 14) {
            consider([a, first, { x, y: b.y - step * 19 }, b]);
          }
        }
      }
      if (!route) consider([a, b]);
      // Bound the crossing comparisons per gap on dense overviews.
      for (const sample of route.samples) {
        const gap = occupied[sample.slot];
        if (gap.length < 48) gap.push(sample);
      }
      route.vertices[0] = route.shared ? trunk.start : remember(a, route.start, 0);
      route.vertices[route.vertices.length - 1] = remember(b, route.end, 3);
      if (route.vertices.length === 4) {
        if (!route.shared && bends[firstGap].length < 48) bends[firstGap].push(route.vertices[1]);
        if (bends[lastGap].length < 48) bends[lastGap].push(route.vertices[2]);
      }
      const full = roundedRail(route.vertices);
      // Paint the common segment once. Highlighting needs the entire
      // connection even when the previous branch is unrelated.
      const visible = route.shared ? roundedRail([trunk.fork, ...route.vertices.slice(2)]) : full;
      paths.set(edge, {
        full, visible, fade: long, shared: route.shared, top: a.y, bottom: route.vertices.at(-1).y,
        turn: route.vertices.length === 4 ? route.vertices[2].y - 12 : b.y - 60
      });
      if (long && route.vertices.length === 4) {
        const [start, first, last] = route.vertices;
        trunks.set(a, {
          start, first, row: b.row, sample: route.samples.at(-1),
          fork: { x: last.x, y: last.y - 12 }
        });
      }
    }
    return paths;
  }

  function initializeCurriculumGraph(root) {
    if (!root || root.curriculumGraphInitialized) return;
    root.curriculumGraphInitialized = true;

    const layout = root.querySelector(".curriculum-graph__layout");
    const svg = root.querySelector(".curriculum-graph__svg");
    const pathLayer = root.querySelector("[data-curriculum-graph-paths]");
    if (!layout || !svg || !pathLayer) return;

    const nodes = new Map();
    let nodeLaneCount = 1;
    root.querySelectorAll("[data-curriculum-node]").forEach(function (item) {
      nodes.set(item.dataset.unitId, item);
      nodeLaneCount = Math.max(nodeLaneCount, (Number(item.dataset.nodeLane) || 0) + 1);
    });
    const edges = Array.from(root.querySelectorAll("[data-curriculum-edge]")).map(function (edge) {
      return {
        prerequisiteID: edge.dataset.prerequisiteId,
        dependentID: edge.dataset.dependentId,
        proposalState: edge.dataset.proposalState || ""
      };
    });
    const boundaries = Array.from(root.querySelectorAll("[data-curriculum-boundary]")).map(function (boundary) {
      return {
        unitID: boundary.dataset.unitId,
        direction: boundary.dataset.direction,
        count: Number(boundary.dataset.count) || 0
      };
    });
    const incoming = new Map();
    const outgoing = new Map();
    edges.forEach(function (edge) {
      if (!incoming.has(edge.dependentID)) incoming.set(edge.dependentID, []);
      if (!outgoing.has(edge.prerequisiteID)) outgoing.set(edge.prerequisiteID, []);
      incoming.get(edge.dependentID).push(edge);
      outgoing.get(edge.prerequisiteID).push(edge);
    });

    let peak = 0, passing = 0;
    for (const id of nodes.keys()) {
      passing -= incoming.get(id)?.length || 0;
      peak = Math.max(peak, passing);
      passing += outgoing.get(id)?.length || 0;
    }
    const dense = peak > 10;
    let renderedPaths = [];
    let highlightedUnitID = "";
    let frame = 0;

    function scheduleDraw() {
      window.cancelAnimationFrame(frame);
      frame = window.requestAnimationFrame(draw);
    }

    function draw() {
      if (!root.isConnected || root.clientWidth === 0) return;
      const rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
      const anchorWidth = (root.clientWidth <= 32 * rem ? 1.1 : 1.2) * rem;
      const preferredBoundaryGutter = boundaries.length ? 18 : 0;
      const row = root.querySelector(".curriculum-graph__row");
      const rowStyle = row ? getComputedStyle(row) : null;
      const item = root.querySelector(".curriculum-graph__item");
      const currentGraphWidth = item ? parseFloat(getComputedStyle(item).gridTemplateColumns) : 0;
      const rowPadding = rowStyle ? Math.max(0, parseFloat(rowStyle.paddingLeft) - currentGraphWidth) + parseFloat(rowStyle.paddingRight) : 72;
      const usableWidth = Math.max(0, root.clientWidth - rowPadding);
      // Reserve readable text first; exceptionally narrow panels share the
      // available width instead of imposing a minimum wider than the panel.
      const priorityWidth = root.querySelector(".curriculum-graph__priority")?.offsetWidth || 0;
      const fixedGraphWidth = priorityWidth + 16 + anchorWidth + 2 * preferredBoundaryGutter;
      const labelWidth = Math.max(7 * rem, Math.min(9 * rem, usableWidth - 128));
      const extraWidth = Math.min(256, (nodeLaneCount - 1) * 64 + 56);
      const available = Math.max(0, usableWidth - labelWidth - fixedGraphWidth);
      const room = Math.max(0, usableWidth - fixedGraphWidth - 18 * rem);
      const expansion = dense ? Math.min(Math.max(0, room - extraWidth), 128, (peak - 10) * 9) : 0;
      const extra = Math.min(available, extraWidth + expansion);
      const graphWidth = Math.min(usableWidth, fixedGraphWidth + extra);
      const sideSpace = Math.min(28 + expansion / 4, Math.max(0, extra - 32 * (nodeLaneCount - 1)) / 2);
      const laneSpacing = (extra - 2 * sideSpace) / Math.max(1, nodeLaneCount - 1);
      root.style.setProperty("--curriculum-graph-width", graphWidth + "px");
      root.style.setProperty("--curriculum-lane-spacing", laneSpacing + "px");
      root.style.setProperty("--curriculum-boundary-gutter", (preferredBoundaryGutter + sideSpace) + "px");

      frame = window.requestAnimationFrame(function () {
        if (!root.isConnected || root.clientWidth === 0) return;
        const layoutBox = layout.getBoundingClientRect();
        svg.setAttribute("viewBox", "0 0 " + layoutBox.width + " " + layoutBox.height);
        svg.setAttribute("width", layoutBox.width);
        svg.setAttribute("height", layoutBox.height);
        renderedPaths = [];

        function anchorPoint(item) {
          const anchor = item.querySelector("[data-curriculum-anchor]");
          if (!anchor) return null;
          const box = anchor.getBoundingClientRect();
          return {
            x: box.left - layoutBox.left + box.width / 2,
            y: box.top - layoutBox.top + box.height / 2,
            width: box.width,
            height: box.height
          };
        }

        const nodePoints = new Map();
        nodes.forEach(function (item, unitID) {
          const point = anchorPoint(item);
          if (!point) return;
          point.row = nodePoints.size;
          nodePoints.set(unitID, point);
        });
        if (nodePoints.size !== nodes.size || !layoutBox.height) return;
        const routes = flowPaths(nodePoints, edges, graphWidth, preferredBoundaryGutter, dense, priorityWidth);
        const paths = document.createDocumentFragment();
        edges.forEach(function (edge) {
          if (!routes.has(edge)) return;
          const path = document.createElementNS(svgNamespace, "path");
          const route = routes.get(edge);
          path.setAttribute("d", route.visible);
          // Stay muted through every fork. Only the branch turning
          // toward its destination regains contrast.
          if (route.fade) {
            const gradient = document.createElementNS(svgNamespace, "linearGradient");
            gradient.id = pathLayer.dataset.arrowMarker + "-fade-" + renderedPaths.length;
            gradient.setAttribute("gradientUnits", "userSpaceOnUse");
            gradient.setAttribute("x1", "0");
            gradient.setAttribute("x2", "0");
            gradient.setAttribute("y1", route.top);
            gradient.setAttribute("y2", route.bottom);
            const height = route.bottom - route.top;
            const turn = (route.turn - route.top) / height;
            // The curve overlaps the continuing track for a few pixels.
            // Use an opaque tint so the two strokes cannot darken the fork.
            const ink = "var(--color-muted)";
            const faint = "color-mix(in srgb, var(--color-muted) 42%, var(--color-panel-start))";
            const stops = route.shared ? [] : [[0, ink], [Math.min(turn, 90 / height), faint]];
            stops.push([turn, faint], [1, ink]);
            for (const [offset, color] of stops) {
              const stop = document.createElementNS(svgNamespace, "stop");
              stop.setAttribute("offset", offset);
              stop.setAttribute("stop-color", color);
              gradient.appendChild(stop);
            }
            paths.appendChild(gradient);
            path.classList.add("curriculum-graph__edge--faded");
            path.style.setProperty("--edge-ink", "url(#" + gradient.id + ")");
          }
          const arrowMarker = edge.proposalState
            ? pathLayer.dataset.proposedArrowMarker
            : pathLayer.dataset.arrowMarker;
          path.setAttribute("marker-end", "url(#" + arrowMarker + ")");
          path.classList.add("curriculum-graph__edge");
          if (edge.proposalState) {
            path.classList.add("curriculum-graph__edge--proposed", "is-proposal-" + edge.proposalState);
          }
          paths.appendChild(path);
          renderedPaths.push({ edge, path, route });
        });
        boundaries.forEach(function (boundary) {
          const point = nodePoints.get(boundary.unitID);
          if (!point) return;
          const isPrerequisite = boundary.direction === "prerequisites";
          const nodeEdgeX = point.x + (isPrerequisite ? -point.width / 2 : point.width / 2);
          const outerX = isPrerequisite
            ? priorityWidth + 4
            : graphWidth - 4;
          const y = point.y;
          const startX = isPrerequisite ? outerX : nodeEdgeX;
          const endX = isPrerequisite ? nodeEdgeX : outerX;
          const path = document.createElementNS(svgNamespace, "path");
          path.setAttribute("d", "M " + startX + " " + y + " H " + endX);
          path.setAttribute("marker-end", "url(#" + pathLayer.dataset.boundaryArrowMarker + ")");
          path.classList.add("curriculum-graph__edge", "curriculum-graph__edge--boundary");
          paths.appendChild(path);
          const count = document.createElementNS(svgNamespace, "text");
          count.setAttribute("x", isPrerequisite ? outerX + 2 : outerX - 2);
          count.setAttribute("y", y - 9);
          count.setAttribute("text-anchor", isPrerequisite ? "start" : "end");
          count.classList.add("curriculum-graph__boundary-count");
          count.textContent = "+" + boundary.count;
          paths.appendChild(count);
          renderedPaths.push({ boundary: boundary, path: path, count: count });
        });
        pathLayer.replaceChildren(paths);
        applyHighlight(highlightedUnitID);
      });
    }

    function collectRelations(unitID) {
      const nodeDistances = new Map([[unitID, 0]]);
      const edgeDistances = new Map();
      function visit(adjacency, nextKey) {
        const distances = new Map([[unitID, 0]]);
        const pending = [unitID];
        for (let index = 0; index < pending.length; index += 1) {
          const currentID = pending[index];
          const currentDistance = distances.get(currentID);
          (adjacency.get(currentID) || []).forEach(function (edge) {
            const key = edge.prerequisiteID + ":" + edge.dependentID;
            const knownEdgeDistance = edgeDistances.get(key);
            if (knownEdgeDistance === undefined || currentDistance < knownEdgeDistance) {
              edgeDistances.set(key, currentDistance);
            }
            const nextID = edge[nextKey];
            const nextDistance = currentDistance + 1;
            const knownDirectionDistance = distances.get(nextID);
            if (knownDirectionDistance === undefined || nextDistance < knownDirectionDistance) {
              distances.set(nextID, nextDistance);
              pending.push(nextID);
            }
            const knownNodeDistance = nodeDistances.get(nextID);
            if (knownNodeDistance === undefined || nextDistance < knownNodeDistance) {
              nodeDistances.set(nextID, nextDistance);
            }
          });
        }
      }
      visit(incoming, "prerequisiteID");
      visit(outgoing, "dependentID");
      return { nodes: nodeDistances, edges: edgeDistances };
    }

    function applyHighlight(unitID) {
      const selected = unitID && nodes.has(unitID);
      const relations = selected ? collectRelations(unitID) : { nodes: new Map(), edges: new Map() };
      root.classList.toggle("is-filtering", Boolean(selected));
      nodes.forEach(function (item, id) {
        const distance = relations.nodes.get(id);
        item.classList.toggle("is-related", distance !== undefined);
        if (distance === undefined) delete item.dataset.relationDistance;
        else item.dataset.relationDistance = String(Math.min(distance, 4));
      });
      renderedPaths.forEach(function (rendered) {
        if (rendered.boundary) {
          const distance = relations.nodes.get(rendered.boundary.unitID);
          const related = distance !== undefined;
          rendered.path.classList.toggle("is-related", related);
          if (related) rendered.path.dataset.relationDistance = String(Math.min(distance, 4));
          else delete rendered.path.dataset.relationDistance;
          if (rendered.count) {
            rendered.count.classList.toggle("is-related", related);
            if (related) rendered.count.dataset.relationDistance = String(Math.min(distance, 4));
            else delete rendered.count.dataset.relationDistance;
          }
          return;
        }
        const key = rendered.edge.prerequisiteID + ":" + rendered.edge.dependentID;
        const distance = relations.edges.get(key);
        const related = distance !== undefined;
        rendered.path.classList.toggle("is-related", related);
        if (related) rendered.path.dataset.relationDistance = String(Math.min(distance, 4));
        else delete rendered.path.dataset.relationDistance;
        if (rendered.route.visible !== rendered.route.full) {
          rendered.path.setAttribute("d", related ? rendered.route.full : rendered.route.visible);
        }
        const arrowMarker = related
          ? pathLayer.dataset.highlightedArrowMarker
          : rendered.edge.proposalState
            ? pathLayer.dataset.proposedArrowMarker
            : pathLayer.dataset.arrowMarker;
        rendered.path.setAttribute("marker-end", "url(#" + arrowMarker + ")");
      });
    }

    root.addEventListener("mouseover", function (event) {
      const item = event.target.closest("[data-curriculum-node]");
      if (!item) return;
      const previousItem = event.relatedTarget && event.relatedTarget.closest ?
        event.relatedTarget.closest("[data-curriculum-node]") : null;
      if (previousItem === item) return;
      highlightedUnitID = item.dataset.unitId;
      applyHighlight(highlightedUnitID);
    });
    root.addEventListener("mouseout", function (event) {
      const item = event.target.closest("[data-curriculum-node]");
      if (!item) return;
      const nextItem = event.relatedTarget && event.relatedTarget.closest ?
        event.relatedTarget.closest("[data-curriculum-node]") : null;
      if (nextItem === item) return;
      highlightedUnitID = "";
      applyHighlight("");
    });
    root.addEventListener("focusin", function (event) {
      const item = event.target.closest("[data-curriculum-node]");
      if (!item) return;
      highlightedUnitID = item.dataset.unitId;
      applyHighlight(highlightedUnitID);
    });
    root.addEventListener("focusout", function () {
      window.requestAnimationFrame(function () {
        if (!root.contains(document.activeElement)) {
          highlightedUnitID = "";
          applyHighlight("");
        }
      });
    });
    root.addEventListener("keydown", function (event) {
      if (event.key !== "Escape") return;
      highlightedUnitID = "";
      applyHighlight("");
      if (document.activeElement && document.activeElement.blur) document.activeElement.blur();
    });

    if (window.ResizeObserver) new ResizeObserver(scheduleDraw).observe(root);
    else window.addEventListener("resize", scheduleDraw);
    scheduleDraw();
  }

  function initializeCurriculumGraphs(root) {
    if (root.matches && root.matches("[data-curriculum-graph]")) initializeCurriculumGraph(root);
    root.querySelectorAll("[data-curriculum-graph]").forEach(initializeCurriculumGraph);
  }

  document.addEventListener("DOMContentLoaded", function () { initializeCurriculumGraphs(document); });
  document.addEventListener("htmx:load", function (event) {
    initializeCurriculumGraphs(event.detail.elt || document);
  });
  document.addEventListener("input", function (event) {
    if (event.target.matches(".learn-graph-range input")) {
      event.target.closest("label").querySelector("output").value = event.target.value;
    }
  });

  document.addEventListener("htmx:configRequest", function (event) {
    const trigger = event.detail.elt;
    if (trigger?.closest?.("#learn-graph-settings")) return;
    const explorer = trigger && trigger.closest && trigger.closest("#curriculum-explorer");
    const graph = explorer && explorer.querySelector("[data-curriculum-graph]");
    if (!graph || graph.classList.contains("curriculum-graph--large")) return;
    const nodes = Array.from(graph.querySelectorAll("[data-curriculum-node]"));
    event.detail.parameters.layout_order = nodes.map(function (node) {
      return node.dataset.unitId;
    }).join(",");
  });
})();
