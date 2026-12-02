using System;
using System.IO;
using System.Globalization;
using System.Text;
using Autodesk.AutoCAD.DatabaseServices;
using Autodesk.AutoCAD.Geometry;
using Autodesk.AutoCAD.Runtime;

[assembly: CommandClass(typeof(Cdrp.XrefReport))]

namespace Cdrp
{
    public sealed class XrefReport
    {
        [CommandMethod("CDRP_XREF_REPORT")]
        public static void WriteReport()
        {
            var database = HostApplicationServices.WorkingDatabase;
            string output = Environment.GetEnvironmentVariable("CDRP_XREF_REPORT_FILE");
            using (var writer = new StreamWriter(output, false, new UTF8Encoding(false)))
            {
                XrefGraph graph = database.GetHostDwgXrefGraph(true);
                for (int i = 1; i < graph.NumNodes; i++)
                {
                    XrefGraphNode node = graph.GetXrefNode(i);
                    XrefStatus status = node.XrefStatus;
                    var reference = status == XrefStatus.Resolved ? node.Database : null;
                    string found = reference == null ? "" : reference.Filename;
                    writer.WriteLine(Encode(node.Name) + "\t" + status + "\t" + Encode(found));
                }
                WriteLayouts(database, writer);
                try { WriteModelFrames(database, writer); }
                catch (System.Exception ex) { writer.WriteLine("FRAME_ERROR\t" + Encode(ex.Message)); }
                writer.WriteLine("COMPLETE");
            }
        }

        private static void WriteLayouts(Database database, StreamWriter writer)
        {
            using (var transaction = database.TransactionManager.StartTransaction())
            {
                var layouts = (DBDictionary)transaction.GetObject(database.LayoutDictionaryId, OpenMode.ForRead);
                foreach (DBDictionaryEntry entry in layouts)
                {
                    var layout = (Layout)transaction.GetObject(entry.Value, OpenMode.ForRead);
                    if (!layout.ModelType)
                        writer.WriteLine("PLOT_LAYOUT_NAME\t" + Encode(layout.LayoutName));
                }
            }
        }

        private static void WriteModelFrames(Database db, StreamWriter writer)
        {
            using (var tr = db.TransactionManager.StartTransaction())
            {
                var table = (BlockTable)tr.GetObject(db.BlockTableId, OpenMode.ForRead);
                var model = (BlockTableRecord)tr.GetObject(table[BlockTableRecord.ModelSpace], OpenMode.ForRead);
                foreach (ObjectId id in model)
                {
                    var entity = tr.GetObject(id, OpenMode.ForRead) as Entity;
                    if (entity == null || !IsVisible(entity, tr)) continue;
                    var line = entity as Polyline;
                    var block = entity as BlockReference;
                    Extents3d bounds;
                    if (line != null && TryRectangle(line, Matrix3d.Identity, out bounds))
                    {
                        WriteFrame(writer, entity, "POLYLINE", "", bounds, db.Insunits.ToString());
                    }
                    else if (block != null)
                    {
                        var definition = (BlockTableRecord)tr.GetObject(block.BlockTableRecord, OpenMode.ForRead);
                        if (definition.IsUnloaded) continue;
                        if (!block.ExtensionDictionary.IsNull)
                        {
                            var dict = (DBDictionary)tr.GetObject(block.ExtensionDictionary, OpenMode.ForRead);
                            if (dict.Contains("ACAD_FILTER")) continue;
                        }
                        string kind = definition.IsFromExternalReference ? "XREF" : "BLOCK";
                        foreach (ObjectId child in definition)
                        {
                            var border = tr.GetObject(child, OpenMode.ForRead) as Polyline;
                            if (border != null && IsVisible(border, tr) &&
                                TryRectangle(border, block.BlockTransform, out bounds))
                                WriteFrame(writer, entity, kind, definition.Name, bounds, db.Insunits.ToString());
                        }
                    }
                }
            }
        }

        private static bool IsVisible(Entity entity, Transaction tr)
        {
            var layer = (LayerTableRecord)tr.GetObject(entity.LayerId, OpenMode.ForRead);
            return entity.Visible && !layer.IsOff && !layer.IsFrozen && layer.IsPlottable;
        }

        private static bool TryRectangle(Polyline line, Matrix3d transform, out Extents3d bounds)
        {
            bounds = new Extents3d();
            if (!line.Closed || line.NumberOfVertices != 4) return false;
            var points = new Point3d[4];
            for (int i = 0; i < points.Length; i++)
            {
                if (Math.Abs(line.GetBulgeAt(i)) > 1e-10) return false;
                points[i] = line.GetPoint3dAt(i).TransformBy(transform);
                if (i == 0) bounds = new Extents3d(points[i], points[i]);
                else bounds.AddPoint(points[i]);
            }
            double width = bounds.MaxPoint.X - bounds.MinPoint.X;
            double height = bounds.MaxPoint.Y - bounds.MinPoint.Y;
            double tolerance = Math.Max(width, height) * 1e-6;
            if (!(width > tolerance && height > tolerance)) return false;
            for (int i = 0; i < points.Length; i++)
            {
                Point3d a = points[i], b = points[(i + 1) % 4];
                if (Math.Abs(a.Z - points[0].Z) > tolerance) return false;
                double dx = Math.Abs(a.X - b.X), dy = Math.Abs(a.Y - b.Y);
                if (!(dx <= tolerance && Math.Abs(dy - height) <= tolerance ||
                      dy <= tolerance && Math.Abs(dx - width) <= tolerance)) return false;
                // Each corner must be distinct. This rejects retraced edges.
                for (int j = 0; j < i; j++)
                    if (a.DistanceTo(points[j]) <= tolerance) return false;
            }
            return true;
        }

        private static void WriteFrame(StreamWriter writer, Entity entity, string kind, string name, Extents3d bounds, string units)
        {
            writer.WriteLine(String.Format(CultureInfo.InvariantCulture,
                "FRAME\t{0}\t{1}\t{2}\t{3:R}\t{4:R}\t{5:R}\t{6:R}\t{7}",
                entity.Handle, kind, Encode(name), bounds.MinPoint.X, bounds.MinPoint.Y,
                bounds.MaxPoint.X, bounds.MaxPoint.Y, units));
        }

        [LispFunction("CDRP_XREF_CHECK_SIZE")]
        public static string CheckFrameSize(ResultBuffer arguments)
        {
            try
            {
                TypedValue[] args = arguments.AsArray();
                string name = (string)args[0].Value;
                string target = (string)args[1].Value;
                XrefGraph graph = HostApplicationServices.WorkingDatabase.GetHostDwgXrefGraph(true);
                Database source = null;
                for (int i = 1; i < graph.NumNodes; i++)
                {
                    XrefGraphNode node = graph.GetXrefNode(i);
                    if (String.Equals(node.Name, name, StringComparison.OrdinalIgnoreCase))
                    {
                        if (node.XrefStatus == XrefStatus.Resolved) source = node.Database;
                        break;
                    }
                }
                if (source == null) return "XREF_FRAME_SIZE_UNKNOWN: source XREF is not resolved";
                using (var replacement = new Database(false, true))
                {
                    replacement.ReadDwgFile(target, FileOpenMode.OpenForReadAndAllShare, false, null);
                    Point2d oldSize, newSize;
                    if (!TryFrameSize(source, out oldSize) || !TryFrameSize(replacement, out newSize))
                        return "XREF_FRAME_SIZE_UNKNOWN: no measurable 2D model geometry";
                    if (!SameFrameSize(oldSize, newSize))
                        return String.Format(CultureInfo.InvariantCulture,
                            "XREF_FRAME_SIZE_MISMATCH: {0:0.###} x {1:0.###} -> {2:0.###} x {3:0.###}",
                            oldSize.X, oldSize.Y, newSize.X, newSize.Y);
                    return "OK";
                }
            }
            catch (System.Exception ex) { return "XREF_FRAME_SIZE_UNKNOWN: " + ex.Message; }
        }

        private static bool SameFrameSize(Point2d oldSize, Point2d newSize)
        {
            // The measurement includes all visible model geometry, including the title block.
            // Keep the long-edge tolerance tight to preserve the extension length.
            const double longEdgeTolerance = 0.005;
            const double shortEdgeTolerance = 0.0125;
            bool widthIsLongEdge = oldSize.X >= oldSize.Y;
            return SameLength(oldSize.X, newSize.X, widthIsLongEdge ? longEdgeTolerance : shortEdgeTolerance) &&
                   SameLength(oldSize.Y, newSize.Y, widthIsLongEdge ? shortEdgeTolerance : longEdgeTolerance);
        }

        private static bool SameLength(double oldLength, double newLength, double tolerance)
        {
            return Math.Abs(oldLength - newLength) <= Math.Max(oldLength, newLength) * tolerance;
        }

        private static bool TryFrameSize(Database db, out Point2d size)
        {
            size = new Point2d();
            Extents3d extents = new Extents3d();
            bool found = false;
            using (var tr = db.TransactionManager.StartTransaction())
            {
                var table = (BlockTable)tr.GetObject(db.BlockTableId, OpenMode.ForRead);
                var model = (BlockTableRecord)tr.GetObject(table[BlockTableRecord.ModelSpace], OpenMode.ForRead);
                foreach (ObjectId id in model)
                {
                    var entity = tr.GetObject(id, OpenMode.ForRead) as Entity;
                    if (entity == null || !entity.Visible) continue;
                    var bounds = entity.Bounds;
                    if (!bounds.HasValue) continue;
                    if (found) extents.AddExtents(bounds.Value);
                    else { extents = bounds.Value; found = true; }
                }
            }
            if (!found) return false;
            size = new Point2d(extents.MaxPoint.X - extents.MinPoint.X,
                               extents.MaxPoint.Y - extents.MinPoint.Y);
            return size.X > 0 && size.Y > 0 && !Double.IsInfinity(size.X) && !Double.IsInfinity(size.Y);
        }

        private static string Encode(string value)
        {
            return Convert.ToBase64String(Encoding.UTF8.GetBytes(value ?? ""));
        }
    }
}
