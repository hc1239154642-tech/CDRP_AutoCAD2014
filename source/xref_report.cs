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
                writer.WriteLine("COMPLETE");
            }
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
                    if (!SameLength(oldSize.X, newSize.X) || !SameLength(oldSize.Y, newSize.Y))
                        return String.Format(CultureInfo.InvariantCulture,
                            "XREF_FRAME_SIZE_MISMATCH: {0:0.###} x {1:0.###} -> {2:0.###} x {3:0.###}",
                            oldSize.X, oldSize.Y, newSize.X, newSize.Y);
                    return "OK";
                }
            }
            catch (System.Exception ex) { return "XREF_FRAME_SIZE_UNKNOWN: " + ex.Message; }
        }

        private static bool SameLength(double oldLength, double newLength)
        {
            return Math.Abs(oldLength - newLength) <= Math.Max(oldLength, newLength) * 0.005;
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
